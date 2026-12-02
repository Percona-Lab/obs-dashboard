package qa

import (
	"reflect"
	"testing"

	"github.com/percona/obs-dashboard/internal/store"
)

func bld(pipeline string, params map[string]any) Build {
	if params == nil {
		params = map[string]any{}
	}
	return Build{Pipeline: pipeline, Label: "default", Params: params}
}

func TestIdentityMajorOf(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]any
		label  string
		want   string
	}{
		{"version", map[string]any{"VERSION": "ppg-18.6"}, "", "18"},
		{"upgrade counts for the new major", map[string]any{"NEW_SERVER_VERSION": "15.19", "OLD_SERVER_VERSION": "14.24"}, "", "15"},
		{"to version", map[string]any{"TO_VERSION": "ppg-19.0", "OBS_PROJECT": "isv:percona:ppg:staging:19"}, "", "19"},
		{"docker tag", map[string]any{"DOCKER_TAG": "17", "SERVER_VERSION": "17.11"}, "", "17"},
		{"obs project", map[string]any{"OBS_PROJECT": "isv:percona:ppg:staging:16:tarballs"}, "", "16"},
		{"label", map[string]any{}, "pgbackrest-pg14", "14"},
		{"empty version", map[string]any{"VERSION": ""}, "", ""},
		{"psp prefix", map[string]any{"VERSION": "psp-17.2"}, "", "17"},
		{"number value", map[string]any{"VERSION": 17.0}, "", "17"},
		{"list value does not panic", map[string]any{"VERSION": []any{"18"}}, "", ""},
		{"nil value", map[string]any{"VERSION": nil}, "", ""},
		{"two-digit major 20", map[string]any{"VERSION": "20.1"}, "", "20"},
		{"ppg prefix 20", map[string]any{"VERSION": "ppg-20.1"}, "", "20"},
		{"staging project 20", map[string]any{"OBS_PROJECT": "x:ppg:staging:20"}, "", "20"},
		{"label pg20", map[string]any{}, "pg20", "20"},
		{"three digits are no major", map[string]any{"VERSION": "200.1"}, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := MajorOf(c.params, c.label); got != c.want {
				t.Errorf("MajorOf = %q, want %q", got, c.want)
			}
		})
	}
}

func TestIdentityOldMajorOf(t *testing.T) {
	if got := OldMajorOf(map[string]any{"OLD_SERVER_VERSION": "14.24"}); got != "14" {
		t.Errorf("got %q, want 14", got)
	}
	if got := OldMajorOf(map[string]any{"FROM_VERSION": "ppg-16.3"}); got != "16" {
		t.Errorf("got %q, want 16", got)
	}
	if got := OldMajorOf(map[string]any{"OLD_SERVER_VERSION": 15.2}); got != "15" {
		t.Errorf("number value: got %q, want 15", got)
	}
	if got := OldMajorOf(map[string]any{"OLD_SERVER_VERSION": []string{"x"}}); got != "" {
		t.Errorf("list value: got %q", got)
	}
	if got := OldMajorOf(map[string]any{"OLD_SERVER_VERSION": "ppg-20.1"}); got != "20" {
		t.Errorf("major 20: got %q", got)
	}
	if got := OldMajorOf(nil); got != "" {
		t.Errorf("nil params: got %q", got)
	}
}

func TestIdentityComponentAndProject(t *testing.T) {
	old := bld("component-generic-parallel", map[string]any{"PRODUCT": "patroni"})
	if got := ComponentOf(old); got != "patroni" {
		t.Errorf("PRODUCT fallback: got %q", got)
	}
	withPkg := old
	withPkg.Package = "percona-pg_repack"
	if got := ComponentOf(withPkg); got != "percona-pg_repack" {
		t.Errorf("package wins: got %q", got)
	}
	if got := ComponentOf(bld("x", map[string]any{"COMPONENT": "c"})); got != "c" {
		t.Errorf("COMPONENT fallback: got %q", got)
	}
	if got := ComponentOf(bld("x", map[string]any{"PRODUCT": 12})); got != "12" {
		t.Errorf("number PRODUCT: got %q", got)
	}
	if got := ComponentOf(bld("x", nil)); got != "" {
		t.Errorf("none: got %q", got)
	}

	for in, want := range map[string]string{
		"isv:percona:ppg:staging:16:tde": "ppg:staging:16:tde",
		"ppg:devel:19":                   "ppg:devel:19",
		"isv:percona:ppg:staging:19":     "ppg:staging:19",
		"other:project":                  "other:project",
		"":                               "",
	} {
		b := bld("x", nil)
		b.Project = in
		if got := ProjectOf(b); got != want {
			t.Errorf("ProjectOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIdentityMainProjects(t *testing.T) {
	mk := func(p string) Build { b := bld("x", nil); b.Project = p; return b }
	builds := []Build{
		mk("isv:percona:ppg:devel:19"),
		mk("isv:percona:ppg:staging:19"),
		mk("isv:percona:ppg:staging:19:tde"),
		mk("isv:percona:ppg:staging:16"),
		mk("isv:percona:ppg:shared:images"),
		mk("isv:percona:ppg:staging:190"),
	}
	want := []string{"ppg:staging:19", "ppg:devel:19"}
	if got := MainProjects(builds, "19"); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := MainProjects(nil, "19"); len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestIdentityKeyAndTitle(t *testing.T) {
	old := bld("component-generic-parallel", map[string]any{"PRODUCT": "patroni"})
	if got := Title(old); got != "component-generic-parallel · patroni" {
		t.Errorf("title = %q", got)
	}
	other := bld("component-generic-parallel", map[string]any{"PRODUCT": "pgbouncer"})
	if KeyOf(old) == KeyOf(other) {
		t.Error("different components must have different keys")
	}

	tde := bld("tde", nil)
	tde.Package = "pg_tde"
	tde.Project = "isv:percona:ppg:staging:16:tde"
	if got := KeyOf(tde).Project; got != "ppg:staging:16:tde" {
		t.Errorf("project = %q", got)
	}
	plain := tde
	plain.Project = "isv:percona:ppg:staging:16"
	if KeyOf(tde) == KeyOf(plain) {
		t.Error("projects must keep keys apart")
	}

	noLabel := bld("p", nil)
	noLabel.Label = ""
	if got := KeyOf(noLabel).Label; got != "default" {
		t.Errorf("empty label key = %q, want default", got)
	}

	up := bld("ppg-upgrade-parallel", map[string]any{"OLD_SERVER_VERSION": "16.3", "NEW_SERVER_VERSION": "17.1"})
	up.Label = "SCENARIO=pg-17-major-upgrade"
	if got := KeyOf(up).OldMajor; got != "16" {
		t.Errorf("old major = %q", got)
	}
	if got := Title(up); got != "ppg-upgrade-parallel · 16 → 17 · SCENARIO=pg-17-major-upgrade" {
		t.Errorf("title = %q", got)
	}
	multi := bld("p", map[string]any{"VERSION": "ppg-18.1"})
	multi.Label = "a,b"
	if got := Title(multi); got != "p · a · b" {
		t.Errorf("title = %q", got)
	}
	same := bld("p", map[string]any{"OLD_SERVER_VERSION": "17.1", "NEW_SERVER_VERSION": "17.2"})
	if got := Title(same); got != "p" {
		t.Errorf("same major title = %q", got)
	}
}

func TestIdentityPlatformsAndFailed(t *testing.T) {
	if got := PlatformsOf(map[string]any{"PLATFORMS": []any{"ol-8", "rhel-9"}}); !reflect.DeepEqual(got, []string{"ol-8", "rhel-9"}) {
		t.Errorf("list: %v", got)
	}
	if got := PlatformsOf(map[string]any{"PLATFORMS": []string{"ol-8"}}); !reflect.DeepEqual(got, []string{"ol-8"}) {
		t.Errorf("string list: %v", got)
	}
	if got := PlatformsOf(map[string]any{"PLATFORMS": "ol-8, rhel-9  debian-12"}); !reflect.DeepEqual(got, []string{"ol-8", "rhel-9", "debian-12"}) {
		t.Errorf("string: %v", got)
	}
	if got := PlatformsOf(map[string]any{"PLATFORMS": 7.0}); len(got) != 0 {
		t.Errorf("number: %v", got)
	}
	if got := PlatformsOf(nil); len(got) != 0 {
		t.Errorf("none: %v", got)
	}

	both := []string{"rocky-8", "rocky-8-arm", "debian-12"}
	if got := FailedPlatforms([]string{"rocky-8-arm"}, both); !reflect.DeepEqual(got, []string{"rocky-8-arm"}) {
		t.Errorf("exact match: %v", got)
	}
	stages := []string{"debian-12", "Prepare", "rhel-9-arm", "Post"}
	if got := FailedPlatforms(stages, nil); !reflect.DeepEqual(got, []string{"debian-12", "rhel-9-arm"}) {
		t.Errorf("no platforms: %v", got)
	}
	if got := FailedPlatforms(nil, both); len(got) != 0 {
		t.Errorf("nothing failed: %v", got)
	}
}

func TestWildcardProject(t *testing.T) {
	for _, c := range [][3]string{
		{"ppg:staging:16:tde", "16", "ppg:staging:*:tde"},
		{"ppg:staging:16", "16", "ppg:staging:*"},
		{"ppg:shared:images", "16", "ppg:shared:images"},
		{"ppg:staging:16:16", "16", "ppg:staging:*:16"},
	} {
		if got := WildcardProject(c[0], c[1]); got != c[2] {
			t.Errorf("WildcardProject(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestMatchMark(t *testing.T) {
	key := func(project, oldMajor string) Key {
		return Key{Pipeline: "ppg-multiOS-parallel", Project: project, Component: "pg_tde", Label: "default", OldMajor: oldMajor}
	}
	mark := func(id int64, k Key, all bool) store.QAKnownFailure {
		m := store.QAKnownFailure{ID: id, Pipeline: k.Pipeline, Project: k.Project, Component: k.Component,
			Name: k.Name, Label: k.Label, OldMajor: k.OldMajor, AllMajors: all}
		if !all {
			m.Major = "16"
		}
		return m
	}

	this := mark(1, key("ppg:staging:16", ""), false)
	got := MatchMark(key("ppg:staging:16", ""), "16", []store.QAKnownFailure{this})
	if got == nil || got.ID != 1 {
		t.Fatalf("this-major mark should match its own key, got %v", got)
	}
	for name, k := range map[string]Key{
		"project":   key("ppg:devel:16", ""),
		"old major": key("ppg:staging:16", "15"),
		"label":     func() Key { k := key("ppg:staging:16", ""); k.Label = "x"; return k }(),
		"component": func() Key { k := key("ppg:staging:16", ""); k.Component = "x"; return k }(),
		"pipeline":  func() Key { k := key("ppg:staging:16", ""); k.Pipeline = "x"; return k }(),
		"name":      func() Key { k := key("ppg:staging:16", ""); k.Name = "ubi9"; return k }(),
	} {
		if got := MatchMark(k, "16", []store.QAKnownFailure{this}); got != nil {
			t.Errorf("this-major mark must not match a different %s", name)
		}
	}

	all := mark(2, key("ppg:staging:*", ""), true)
	for _, c := range []struct{ project, major, old string }{
		{"ppg:staging:16", "16", ""},
		{"ppg:staging:17", "17", ""},
		{"ppg:staging:17", "17", "16"}, // an upgrade build, whatever its old major
	} {
		got := MatchMark(key(c.project, c.old), c.major, []store.QAKnownFailure{all})
		if got == nil || got.ID != 2 {
			t.Errorf("all-majors mark should match %+v, got %v", c, got)
		}
	}
	if got := MatchMark(key("ppg:devel:17", ""), "17", []store.QAKnownFailure{all}); got != nil {
		t.Error("all-majors mark must not match another project family")
	}
	other := key("ppg:staging:17", "")
	other.Label = "x"
	if got := MatchMark(other, "17", []store.QAKnownFailure{all}); got != nil {
		t.Error("all-majors mark must not match a different label")
	}
	other = key("ppg:staging:17", "")
	other.Component = "x"
	if got := MatchMark(other, "17", []store.QAKnownFailure{all}); got != nil {
		t.Error("all-majors mark must not match a different component")
	}

	// both scopes match: the this-major mark wins, whatever the order
	for _, marks := range [][]store.QAKnownFailure{{all, this}, {this, all}} {
		if got := MatchMark(key("ppg:staging:16", ""), "16", marks); got == nil || got.ID != 1 {
			t.Errorf("this-major mark should win, got %v", got)
		}
	}

	if got := MatchMark(key("ppg:staging:16", ""), "16", nil); got != nil {
		t.Errorf("no marks: got %v", got)
	}

	// a project with no major segment: an all-majors mark matches it as is
	shared := mark(3, key("ppg:shared:images", ""), true)
	if got := MatchMark(key("ppg:shared:images", ""), "16", []store.QAKnownFailure{shared}); got == nil || got.ID != 3 {
		t.Errorf("no-major project: got %v", got)
	}
}
