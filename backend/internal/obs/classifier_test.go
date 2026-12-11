package obs

import (
	"reflect"
	"testing"
)

type productSet map[string]bool

func (s productSet) Has(id string) bool { return s[id] }

var testProducts = productSet{"ppg": true, "tools": true}

func TestClassify(t *testing.T) {
	cases := []struct {
		project string
		want    ProjectKind
	}{
		{"ppg:17", KindDev},
		{"ppg:17:containers:ubi9", KindDev},
		{"ppg:releases:17", KindRelease},
		{"ppg:releases:17:containers:ubi9", KindRelease},
		{"PR:pr-42:ppg:17", KindPR},
		{"PR:pr-42:ppg:17:containers:ubi9", KindPR},
		{"ppg:common", KindProductCommon},
		{"ppg:common:deps", KindProductCommon},
		{"ppgcommon", KindProductCommon},
		{"common", KindCommon},
		{"common:containers:ubi9", KindCommon},
		{"isv:other:project", KindUnknown},
		{"isv:percona", KindUnknown},
		{"isv:percona:ppg:17", KindUnknown},
	}
	for _, c := range cases {
		if got := Classify(c.project, testProducts); got != c.want {
			t.Errorf("Classify(%q) = %v, want %v", c.project, got, c.want)
		}
	}
}

func TestIsRealTime(t *testing.T) {
	if !KindDev.IsRealTime() {
		t.Error("KindDev.IsRealTime() should be true")
	}
	if !KindPR.IsRealTime() {
		t.Error("KindPR.IsRealTime() should be true")
	}
	if !KindProductCommon.IsRealTime() {
		t.Error("KindProductCommon.IsRealTime() should be true")
	}
	if !KindCommon.IsRealTime() {
		t.Error("KindCommon.IsRealTime() should be true")
	}
	if KindRelease.IsRealTime() {
		t.Error("KindRelease.IsRealTime() should be false")
	}
	if KindUnknown.IsRealTime() {
		t.Error("KindUnknown.IsRealTime() should be false")
	}
}

func TestProjectTags(t *testing.T) {
	cases := []struct {
		project string
		want    []string
	}{
		{"ppg:17", []string{"ppg"}},
		{"ppg:17:containers:ubi9", []string{"ppg"}},
		{"ppg:releases:17", []string{"ppg", "release"}},
		{"PR:pr-42:ppg:17", []string{"ppg", "pr"}},
		{"ppg:common", []string{"ppg", "common"}},
		{"ppgcommon", []string{"ppg", "common"}},
		{"common", []string{"common"}},
		{"isv:other", []string{}},
	}
	for _, c := range cases {
		got := ProjectTags(c.project, testProducts)
		if len(got) != len(c.want) {
			t.Errorf("ProjectTags(%q) = %v, want %v", c.project, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("ProjectTags(%q)[%d] = %q, want %q", c.project, i, got[i], c.want[i])
			}
		}
	}
}

func TestClassifyProducts(t *testing.T) {
	cases := []struct {
		project string
		set     productSet
		want    ProjectKind
	}{
		{"tools:common", testProducts, KindProductCommon},
		{"tools:common:deps", testProducts, KindProductCommon},
		{"tools:releases:percona-release", testProducts, KindRelease},
		{"tools:releases:percona-release:containers", testProducts, KindRelease},
		{"tools:releases", testProducts, KindUnknown},
		{"tools:devel", testProducts, KindDev},
		{"tools:devel:x", testProducts, KindDev},
		{"tools:staging:percona-release", testProducts, KindDev},
		{"tools:foo", testProducts, KindUnknown},
		{"tools", testProducts, KindUnknown},
		{"ppg:devel", testProducts, KindDev},
		{"ppg:staging:17", testProducts, KindDev},
		{"ppg:17", testProducts, KindDev},
		{"ppg:17:containers", testProducts, KindDev},
		{"ppg", testProducts, KindUnknown},
		{"ppg:releases", testProducts, KindUnknown},
		{"ppg:common", testProducts, KindProductCommon},
		{"ppgcommon", testProducts, KindProductCommon},
		{"ppgcommon:x", testProducts, KindProductCommon},
		{"PR:pr-1:tools:staging:x", testProducts, KindPR},
		{"PR:pr-5:foo:staging:1", testProducts, KindPR},
		{"PR:pr-9:common:deps", testProducts, KindPR},
		{"common:deps", testProducts, KindCommon},
		{"foo:staging:1", testProducts, KindUnknown},
		// without ppg in the list, the legacy shapes do not apply
		{"ppg:17", productSet{"tools": true}, KindUnknown},
		{"ppgcommon", productSet{"tools": true}, KindUnknown},
		{"ppg:staging:17", productSet{"tools": true}, KindUnknown},
		// whole-segment matching
		{"tools:staging:x", productSet{"tool": true}, KindUnknown},
	}
	for _, c := range cases {
		if got := Classify(c.project, c.set); got != c.want {
			t.Errorf("Classify(%q, %v) = %v, want %v", c.project, c.set, got, c.want)
		}
	}
}

func TestProjectTagsProducts(t *testing.T) {
	cases := []struct {
		project string
		set     productSet
		want    []string
	}{
		{"tools:staging:percona-release", testProducts, []string{"tools"}},
		{"tools:releases:percona-release", testProducts, []string{"tools", "release"}},
		{"tools:common:x", testProducts, []string{"tools", "common"}},
		{"PR:pr-1:tools:staging:x", testProducts, []string{"tools", "pr"}},
		{"PR:pr-42:ppg:17", testProducts, []string{"ppg", "pr"}},
		{"PR:pr-9:common:deps", testProducts, []string{"pr"}},
		{"PR:pr-5:foo:staging:1", testProducts, []string{"pr"}},
		{"common:deps", testProducts, []string{"common"}},
		{"foo:staging:1", testProducts, []string{}},
		{"tools:staging:x", productSet{"tool": true, "tools": true}, []string{"tools"}},
	}
	for _, c := range cases {
		if got := ProjectTags(c.project, c.set); !reflect.DeepEqual(got, c.want) {
			t.Errorf("ProjectTags(%q) = %v, want %v", c.project, got, c.want)
		}
	}
}

func TestProductOf(t *testing.T) {
	cases := []struct {
		project string
		set     productSet
		want    string
	}{
		{"tools:staging:x", testProducts, "tools"},
		{"ppg:17", testProducts, "ppg"},
		{"ppgcommon", testProducts, "ppg"},
		{"ppgcommon", productSet{"tools": true}, ""},
		{"PR:pr-1:tools:staging:x", testProducts, "tools"},
		{"PR:pr-9:common:deps", testProducts, ""},
		{"PR:pr-5:foo:staging:1", testProducts, ""},
		{"common:deps", testProducts, ""},
		{"foo:staging:1", testProducts, ""},
		{"tools:staging:x", productSet{"tool": true}, ""},
	}
	for _, c := range cases {
		if got := ProductOf(c.project, c.set); got != c.want {
			t.Errorf("ProductOf(%q, %v) = %q, want %q", c.project, c.set, got, c.want)
		}
	}
}
