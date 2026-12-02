package qa

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/percona/obs-dashboard/internal/store"
)

var (
	majorVersionRE    = regexp.MustCompile(`^(?:ppg-|psp-)?(\d{2})(?:\.|$)`)
	oldMajorVersionRE = regexp.MustCompile(`^(?:ppg-)?(\d{2})(?:\.|$)`)
	fromProjectRE     = regexp.MustCompile(`:ppg:[a-z]+:(\d{2})(?::|$)`)
	stagingProjectRE  = regexp.MustCompile(`:staging:(\d{2})(?::|$)`)
	labelMajorRE      = regexp.MustCompile(`pg-?(\d{2})\b`)
	ppgProjectRE      = regexp.MustCompile(`(?:^|:)(ppg:.+)$`)
	platformStageRE   = regexp.MustCompile(`^(?:debian|ubuntu|rocky|ol|rhel|oraclelinux|centos|alma)-[a-z0-9.]+(?:-arm)?$`)
	listSplitRE       = regexp.MustCompile(`[\s,]+`)
)

// param reads a parameter as text: missing and null are "", anything else is
// what fmt.Sprint makes of it, so numbers and lists never panic.
func param(params map[string]any, key string) string {
	v, ok := params[key]
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// MajorOf is the PostgreSQL major a build belongs to, "" if unknown.
// Upgrades count toward the major they upgrade into.
func MajorOf(params map[string]any, label string) string {
	for _, key := range []string{"NEW_SERVER_VERSION", "TO_VERSION", "VERSION", "SERVER_VERSION", "DOCKER_TAG"} {
		if m := majorVersionRE.FindStringSubmatch(param(params, key)); m != nil {
			return m[1]
		}
	}
	if m := stagingProjectRE.FindStringSubmatch(param(params, "OBS_PROJECT")); m != nil {
		return m[1]
	}
	if m := labelMajorRE.FindStringSubmatch(label); m != nil {
		return m[1]
	}
	return ""
}

// OldMajorOf is the major an upgrade build upgrades from, "" otherwise.
func OldMajorOf(params map[string]any) string {
	for _, key := range []string{"OLD_SERVER_VERSION", "FROM_VERSION"} {
		if m := oldMajorVersionRE.FindStringSubmatch(param(params, key)); m != nil {
			return m[1]
		}
	}
	// A cross-major upgrade names the project it upgrades from instead.
	if m := fromProjectRE.FindStringSubmatch(":" + param(params, "FROM_OBS_PROJECT")); m != nil {
		return m[1]
	}
	return ""
}

// ComponentOf is the package a package-lane build tests, "" for a project's
// own builds. Older reports have no package: PRODUCT or COMPONENT name it.
func ComponentOf(b Build) string {
	if b.Package != "" {
		return b.Package
	}
	if v := param(b.Params, "PRODUCT"); v != "" {
		return v
	}
	return param(b.Params, "COMPONENT")
}

// ProjectOf is the build's OBS project from "ppg:" on (ppg:staging:19,
// ppg:devel:19, ppg:staging:16:tde, ...), or the project as reported.
func ProjectOf(b Build) string {
	if m := ppgProjectRE.FindStringSubmatch(b.Project); m != nil {
		return m[1]
	}
	return b.Project
}

// MainProjects are the major's own projects among the builds:
// ppg:staging:<major> and ppg:devel:<major>, not subprojects or shared ones.
// Staging comes first.
func MainProjects(builds []Build, major string) []string {
	re := regexp.MustCompile(`^(ppg:[a-z]+:` + regexp.QuoteMeta(major) + `)(?::|$)`)
	seen := map[string]bool{}
	found := []string{}
	for _, b := range builds {
		if m := re.FindStringSubmatch(ProjectOf(b)); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			found = append(found, m[1])
		}
	}
	staging := func(p string) bool { return strings.HasPrefix(p, "ppg:staging:") }
	sort.Slice(found, func(i, j int) bool {
		if staging(found[i]) != staging(found[j]) {
			return staging(found[i])
		}
		return found[i] < found[j]
	})
	return found
}

func labelOrDefault(b Build) string {
	if b.Label == "" {
		return "default"
	}
	return b.Label
}

// KeyOf identifies "the same build" across runs: versions change, this
// doesn't.
func KeyOf(b Build) Key {
	return Key{
		Pipeline:  b.Pipeline,
		Project:   ProjectOf(b),
		Component: ComponentOf(b),
		Name:      b.Name,
		Label:     labelOrDefault(b),
		OldMajor:  OldMajorOf(b.Params),
	}
}

// entryNote is the qa entry's name when it says something the rest of the
// title doesn't: sibling entries (ubi8, pg_tde-upgrade-tde-only) get it, an
// entry named after its package, component or pipeline doesn't.
func entryNote(b Build) string {
	n := strings.TrimPrefix(b.Name, b.Package+".")
	component := strings.TrimPrefix(ComponentOf(b), "percona-")
	switch n {
	case "", b.Pipeline, b.Package, component, param(b.Params, "PRODUCT"):
		return ""
	}
	return n
}

// Title is a human-readable name for the build.
func Title(b Build) string {
	parts := []string{b.Pipeline}
	if c := strings.TrimPrefix(ComponentOf(b), "percona-"); c != "" {
		parts = append(parts, c)
	}
	if n := entryNote(b); n != "" {
		parts = append(parts, n)
	}
	oldMajor := OldMajorOf(b.Params)
	newMajor := MajorOf(b.Params, b.Label)
	if oldMajor != "" && newMajor != "" && oldMajor != newMajor {
		parts = append(parts, oldMajor+" → "+newMajor)
	}
	if b.Label != "" && b.Label != "default" {
		parts = append(parts, strings.ReplaceAll(b.Label, ",", " · "))
	}
	return strings.Join(parts, " · ")
}

// PlatformsOf is the build's PLATFORMS parameter as a list.
func PlatformsOf(params map[string]any) []string {
	out := []string{}
	switch v := params["PLATFORMS"].(type) {
	case string:
		for _, p := range listSplitRE.Split(v, -1) {
			if p != "" {
				out = append(out, p)
			}
		}
	case []string:
		out = append(out, v...)
	case []any:
		for _, p := range v {
			out = append(out, fmt.Sprint(p))
		}
	}
	return out
}

// FailedPlatforms are the platforms whose stage failed. Stage names equal
// platform names, so they match exactly (rocky-8-arm failing doesn't make
// rocky-8 fail). Without a platform list, the failed stages that look like
// platforms are taken.
func FailedPlatforms(failedStages, platforms []string) []string {
	out := []string{}
	if len(platforms) > 0 {
		for _, p := range platforms {
			for _, s := range failedStages {
				if s == p {
					out = append(out, p)
					break
				}
			}
		}
		return out
	}
	for _, s := range failedStages {
		if platformStageRE.MatchString(s) {
			out = append(out, s)
		}
	}
	return out
}

// WildcardProject replaces the first segment of project equal to major with
// "*". A project with no such segment is returned as is.
func WildcardProject(project, major string) string {
	segs := strings.Split(project, ":")
	for i, s := range segs {
		if s == major {
			segs[i] = "*"
			break
		}
	}
	return strings.Join(segs, ":")
}

// MatchMark returns the known-failure mark covering the build key, or nil.
// A this-major mark matches on every key part and on the major, so a mark on
// a project that serves every major stays on the major it was made for. An
// all-majors mark matches when the key's project, with its major replaced by
// "*", equals the mark's, and ignores the old major. A this-major mark wins
// over an all-majors one.
func MatchMark(k Key, major string, marks []store.QAKnownFailure) *store.QAKnownFailure {
	var wild *store.QAKnownFailure
	wp := WildcardProject(k.Project, major)
	for i := range marks {
		m := &marks[i]
		if m.Pipeline != k.Pipeline || m.Component != k.Component || m.Name != k.Name || m.Label != k.Label {
			continue
		}
		if !m.AllMajors {
			if m.Project == k.Project && m.OldMajor == k.OldMajor && m.Major == major {
				return m
			}
		} else if wild == nil && m.Project == wp {
			wild = m
		}
	}
	return wild
}
