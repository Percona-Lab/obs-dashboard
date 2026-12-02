package qa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrJenkinsUnavailable = errors.New("jenkins: unavailable")
	ErrForeignBuildURL    = errors.New("jenkins: build URL is not on the configured Jenkins")
)

const maxJenkinsBody = 8 << 20

// Jenkins reads build details from the configured Jenkins. Build URLs come
// from QA report artifacts and are not trusted: the credentials are only sent
// to URLs for which Owns is true, and redirects are never followed.
type Jenkins struct {
	BaseURL     string // e.g. https://jenkins.example.com/
	User, Token string
	HTTP        *http.Client // nil: 10 s timeout, redirects not followed
}

// Enabled reports whether a base URL is configured.
func (j *Jenkins) Enabled() bool { return j.BaseURL != "" }

// Owns reports whether rawURL is an http(s) URL on the configured Jenkins:
// same scheme, host and port as BaseURL, no userinfo, and a path under the
// base path (on a path-segment boundary, without ".." segments).
func (j *Jenkins) Owns(rawURL string) bool {
	if j.BaseURL == "" {
		return false
	}
	base, err := url.Parse(j.BaseURL)
	if err != nil || !httpURL(base) {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil || !httpURL(u) {
		return false
	}
	if u.User != nil || base.User != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, base.Scheme) || !strings.EqualFold(u.Hostname(), base.Hostname()) || portOf(u) != portOf(base) {
		return false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == ".." {
			return false
		}
	}
	bp := strings.TrimRight(base.Path, "/")
	return u.Path == bp || strings.HasPrefix(u.Path, bp+"/")
}

// portOf is the URL's port, the scheme's default when it names none, so
// https://jenkins/ and https://jenkins:443/ are the same host.
func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

func httpURL(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Hostname() != ""
}

func (j *Jenkins) client() *http.Client {
	c := http.Client{Timeout: 10 * time.Second}
	if j.HTTP != nil {
		c = *j.HTTP
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// get fetches one JSON document. A non-200 status is returned as is.
func (j *Jenkins) get(ctx context.Context, target string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if j.User != "" && j.Token != "" {
		req.SetBasicAuth(j.User, j.Token)
	}
	resp, err := j.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.NewDecoder(io.LimitReader(resp.Body, maxJenkinsBody)).Decode(out)
}

// BuildInfo returns the details of a finished build. ok is false when the
// build is still running or its details could not be read this time. A build
// URL that is not on the configured Jenkins is refused without a request.
func (j *Jenkins) BuildInfo(ctx context.Context, buildURL string, platforms []string) (info BuildInfo, ok bool, err error) {
	if !j.Owns(buildURL) {
		return BuildInfo{}, false, ErrForeignBuildURL
	}
	u, _ := url.Parse(buildURL) // Owns parsed it
	u.RawQuery, u.Fragment, u.RawFragment = "", "", ""
	base := strings.TrimRight(u.String(), "/") + "/"

	var st struct {
		Building bool    `json:"building"`
		Duration float64 `json:"duration"`
		Result   *string `json:"result"`
	}
	code, err := j.get(ctx, base+"api/json?tree=building,duration,result", &st)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // drop the URL from the message
		}
		return BuildInfo{}, false, fmt.Errorf("%w: %v", ErrJenkinsUnavailable, err)
	}
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return BuildInfo{}, false, fmt.Errorf("%w: HTTP %d", ErrJenkinsUnavailable, code)
	case code == http.StatusNotFound:
		// Jenkins deletes old builds: remember it rather than ask again.
		return BuildInfo{URL: buildURL, Missing: true}, true, nil
	case code != http.StatusOK:
		return BuildInfo{}, false, nil
	}
	if st.Building {
		return BuildInfo{}, false, nil
	}
	info = BuildInfo{URL: buildURL, DurationS: st.Duration / 1000}
	if st.Result != nil && *st.Result == "SUCCESS" {
		return info, true, nil
	}
	var wf struct {
		Stages []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"stages"`
	}
	if code, err := j.get(ctx, base+"wfapi/describe", &wf); err != nil || code != http.StatusOK {
		return info, true, nil // keep the duration; platforms stay unknown
	}
	failed := []string{}
	for _, s := range wf.Stages {
		if s.Status == "FAILED" || s.Status == "UNSTABLE" {
			failed = append(failed, s.Name)
		}
	}
	fp := FailedPlatforms(failed, platforms)
	info.FailedPlatforms = &fp
	return info, true, nil
}
