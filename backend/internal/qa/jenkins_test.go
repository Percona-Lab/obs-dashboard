package qa

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func jenkinsServer(t *testing.T, h http.HandlerFunc) (*httptest.Server, *Jenkins) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, &Jenkins{BaseURL: srv.URL + "/", User: "u", Token: "tok"}
}

func TestJenkinsBuildInfoSuccess(t *testing.T) {
	var wfapi int32
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "wfapi") {
			atomic.AddInt32(&wfapi, 1)
		}
		w.Write([]byte(`{"building":false,"duration":90000,"result":"SUCCESS"}`))
	})
	url := srv.URL + "/job/x/1/"
	info, ok, err := j.BuildInfo(context.Background(), url, nil)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if info.DurationS != 90 || info.FailedPlatforms != nil || info.URL != url {
		t.Fatalf("info = %+v", info)
	}
	if wfapi != 0 {
		t.Fatal("wfapi was called for a successful build")
	}
}

func TestJenkinsBuildInfoFailedStages(t *testing.T) {
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "wfapi/describe") {
			w.Write([]byte(`{"stages":[{"name":"debian-12","status":"FAILED"},{"name":"rocky-9","status":"SUCCESS"}]}`))
			return
		}
		w.Write([]byte(`{"building":false,"duration":5000,"result":"FAILURE"}`))
	})
	info, ok, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", []string{"debian-12", "rocky-9"})
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if info.FailedPlatforms == nil || !reflect.DeepEqual(*info.FailedPlatforms, []string{"debian-12"}) {
		t.Fatalf("FailedPlatforms = %v", info.FailedPlatforms)
	}
}

func TestJenkinsBuildInfoUnstableStage(t *testing.T) {
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "wfapi/describe") {
			w.Write([]byte(`{"stages":[{"name":"rocky-9","status":"UNSTABLE"}]}`))
			return
		}
		w.Write([]byte(`{"building":false,"duration":5000,"result":"UNSTABLE"}`))
	})
	info, _, _ := j.BuildInfo(context.Background(), srv.URL+"/job/x/1", []string{"rocky-9"})
	if info.FailedPlatforms == nil || !reflect.DeepEqual(*info.FailedPlatforms, []string{"rocky-9"}) {
		t.Fatalf("FailedPlatforms = %v", info.FailedPlatforms)
	}
}

func TestJenkinsBuildInfoRunning(t *testing.T) {
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"building":true,"duration":0,"result":null}`))
	})
	_, ok, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", nil)
	if ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestJenkinsBuildInfoMissing(t *testing.T) {
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	info, ok, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", nil)
	if err != nil || !ok || !info.Missing {
		t.Fatalf("info=%+v ok=%v err=%v", info, ok, err)
	}
}

func TestJenkinsBuildInfoRefused(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		})
		_, ok, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", nil)
		if ok || !errors.Is(err, ErrJenkinsUnavailable) {
			t.Fatalf("code %d: ok=%v err=%v", code, ok, err)
		}
	}
}

func TestJenkinsConnectionErrorUnavailable(t *testing.T) {
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {})
	url := srv.URL + "/job/x/1/"
	srv.Close()
	_, ok, err := j.BuildInfo(context.Background(), url, nil)
	if ok || !errors.Is(err, ErrJenkinsUnavailable) {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestJenkinsRedirectNotFollowed(t *testing.T) {
	var other int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&other, 1)
	}))
	defer evil.Close()
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL, http.StatusFound)
	})
	_, ok, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", nil)
	if ok || other != 0 {
		t.Fatalf("ok=%v other=%d err=%v", ok, other, err)
	}
	if err != nil && strings.Contains(err.Error(), "tok") {
		t.Fatal("error leaks the token")
	}
}

func TestJenkinsSendsBasicAuth(t *testing.T) {
	var gotUser, gotPass string
	var hasAuth bool
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotUser, gotPass, hasAuth = r.BasicAuth()
		w.Write([]byte(`{"building":false,"duration":1000,"result":"SUCCESS"}`))
	})
	if _, _, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", nil); err != nil {
		t.Fatal(err)
	}
	if !hasAuth || gotUser != "u" || gotPass != "tok" {
		t.Fatalf("auth = %v %q %q", hasAuth, gotUser, gotPass)
	}
}

func TestJenkinsRefusesForeignURL(t *testing.T) {
	var hits int32
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
	})
	j.BaseURL = srv.URL + "/"
	for _, u := range []string{
		"https://elsewhere.example/job/x/1/",
		"https://jenkins.example.com.evil/job/x/1/",
		"ftp://" + strings.TrimPrefix(srv.URL, "http://") + "/job/x/1/",
		"file:///etc/passwd",
		"::not a url",
	} {
		_, ok, err := j.BuildInfo(context.Background(), u, nil)
		if ok || !errors.Is(err, ErrForeignBuildURL) {
			t.Fatalf("%s: ok=%v err=%v", u, ok, err)
		}
	}
	if hits != 0 {
		t.Fatalf("server saw %d requests", hits)
	}
}

func TestJenkinsWfapiFailureKeepsDuration(t *testing.T) {
	srv, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "wfapi") {
			w.WriteHeader(500)
			return
		}
		w.Write([]byte(`{"building":false,"duration":42000,"result":"FAILURE"}`))
	})
	info, ok, err := j.BuildInfo(context.Background(), srv.URL+"/job/x/1/", []string{"a"})
	if err != nil || !ok || info.DurationS != 42 || info.FailedPlatforms != nil {
		t.Fatalf("info=%+v ok=%v err=%v", info, ok, err)
	}
}

func TestJenkinsOwns(t *testing.T) {
	j := &Jenkins{BaseURL: "https://ci.example.com/jenkins/"}
	cases := []struct {
		base, url string
		want      bool
	}{
		{j.BaseURL, "https://ci.example.com/jenkins/job/x/1/", true},
		{j.BaseURL, "https://ci.example.com/jenkins", true},
		{j.BaseURL, "https://ci.example.com/jenkinsfoo/job/x/1/", false},
		{j.BaseURL, "https://ci.example.com/other/", false},
		{j.BaseURL, "http://ci.example.com/jenkins/job/x/1/", false},
		{j.BaseURL, "https://ci.example.com@evil.example/jenkins/job/x/", false},
		{j.BaseURL, "https://user@ci.example.com/jenkins/job/x/", false},
		{j.BaseURL, "https://ci.example.com:8443/jenkins/job/x/", false},
		{j.BaseURL, "https://ci.example.com.evil/jenkins/job/x/", false},
		{j.BaseURL, "https://ci.example.com/jenkins/../admin/", false},
		{j.BaseURL, "https://ci.example.com/jenkins/%2e%2e/admin/", false},
		{j.BaseURL, "file:///jenkins/", false},
		{j.BaseURL, "", false},
		{"", "https://ci.example.com/jenkins/job/x/", false},
		{"https://ci.example.com", "https://ci.example.com/job/x/1/", true},
		{"http://localhost:8080/", "http://localhost:8080/job/x/1/", true},
		// a default port, written or not, is the same host
		{j.BaseURL, "https://ci.example.com:443/jenkins/job/x/1/", true},
		{"https://ci.example.com:443/jenkins/", "https://ci.example.com/jenkins/job/x/1/", true},
		{"http://ci.example.com/", "http://ci.example.com:80/job/x/1/", true},
		{"http://ci.example.com/", "http://ci.example.com:443/job/x/1/", false},
	}
	for _, c := range cases {
		if got := (&Jenkins{BaseURL: c.base}).Owns(c.url); got != c.want {
			t.Errorf("base %q url %q: got %v want %v", c.base, c.url, got, c.want)
		}
	}
}

func TestJenkinsEnabled(t *testing.T) {
	if (&Jenkins{}).Enabled() || !(&Jenkins{BaseURL: "https://x/"}).Enabled() {
		t.Fatal("Enabled")
	}
}
