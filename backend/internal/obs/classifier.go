package obs

import (
	"strings"
)

// ProjectKind categorises a logical (root-free) OBS project name.
type ProjectKind int

const (
	KindUnknown ProjectKind = iota
	// KindDev covers <product>:devel|staging[:<subproject>] and the legacy ppg:<version>. Container subprojects
	// (e.g. ppg:17:containers:ubi9) intentionally map here, not a separate
	// KindContainer. Container detection is per-package via is_container, not at the
	// project level — this was an explicit design decision. Events from container
	// subprojects therefore use the product tag, not the container tag.
	KindDev           // <product>:devel|staging[:…], legacy ppg:<version>[:…]
	KindPR            // PR:pr-<n>:…
	KindProductCommon // <product>:common[:<subproject>]
	KindCommon        // common[:<subproject>]
	KindRelease       // <product>:releases:<unit>[:…]
)

func (k ProjectKind) IsRealTime() bool {
	switch k {
	case KindDev, KindPR, KindProductCommon, KindCommon:
		return true
	}
	return false
}

// ProductSet is the set of product ids the dashboard tracks.
type ProductSet interface{ Has(id string) bool }

// Classify returns the ProjectKind of a logical (root-free) project name by
// its structure, e.g. "tools:staging:x", "PR:pr-42:ppg:17",
// "ppg:releases:17", "common". Only projects of a product in products are
// classified as anything but KindPR, KindCommon or KindUnknown.
func Classify(project string, products ProductSet) ProjectKind {
	parts := strings.Split(project, ":")
	switch parts[0] {
	case "PR":
		return KindPR
	case "common":
		return KindCommon
	case "ppgcommon":
		// Legacy flat-form project name for PPG common packages.
		if products.Has("ppg") {
			return KindProductCommon
		}
		return KindUnknown
	}
	if !products.Has(parts[0]) || len(parts) < 2 {
		return KindUnknown
	}
	switch parts[1] {
	case "common":
		return KindProductCommon
	case "releases":
		if len(parts) >= 3 {
			return KindRelease
		}
		return KindUnknown
	case "devel", "staging":
		return KindDev
	}
	if parts[0] == "ppg" {
		// Legacy two-tier shape ppg:<version>[:…].
		return KindDev
	}
	return KindUnknown
}

// ProductOf returns the product a logical project belongs to: the first
// segment, or the segment after "PR:<pr>:" for PR projects; "" when that
// segment is not in products. "ppgcommon" yields "ppg" when ppg is in products.
func ProductOf(project string, products ProductSet) string {
	parts := strings.Split(project, ":")
	if parts[0] == "PR" {
		if len(parts) < 3 {
			return ""
		}
		parts = parts[2:]
	}
	if parts[0] == "ppgcommon" && products.Has("ppg") {
		return "ppg"
	}
	if products.Has(parts[0]) {
		return parts[0]
	}
	return ""
}

// ProjectTags returns the tag slice to store on packages belonging to project.
func ProjectTags(project string, products ProductSet) []string {
	kind := Classify(project, products)
	if kind == KindCommon {
		return []string{"common"}
	}
	if kind == KindUnknown {
		return []string{}
	}
	tags := []string{}
	if id := ProductOf(project, products); id != "" {
		tags = append(tags, id)
	}
	switch kind {
	case KindPR:
		tags = append(tags, "pr")
	case KindProductCommon:
		tags = append(tags, "common")
	case KindRelease:
		tags = append(tags, "release")
	}
	return tags
}
