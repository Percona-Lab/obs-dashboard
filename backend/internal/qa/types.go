// Package qa collects the nightly QA runs and works out which builds are
// failing, since when, and which failures are known.
package qa

import (
	"time"

	"github.com/percona/obs-dashboard/internal/store"
)

const (
	Workflow       = "obs-nightly-qa.yml"
	SchedulePath   = ".github/nightly-qa-schedule.yml"
	ScheduleRef    = "main"
	RunsListed     = 40
	RunsShown      = 5
	SlowFactor     = 1.5
	Retention      = 90 * 24 * time.Hour
	RefreshIdle    = 10 * time.Minute
	RefreshActive  = time.Minute
	JenkinsWorkers = 8
	JobPrefix      = "OBS QA /"
	ArtifactPrefix = "qa-report"
	JobNameFile    = "qa-job.txt"
)

// Build is one Jenkins build reported by a QA run.
type Build struct {
	Pipeline string `json:"pipeline"`
	Project  string `json:"project"`
	Package  string `json:"package"`
	Name     string `json:"name"` // the qa entry's name, "" if unnamed or an older report
	// NoName: the report was written before reports carried entry names, so
	// Name says nothing. Such a build's key changes once its entry is named
	// in a later report: it cannot be marked.
	NoName   bool           `json:"no_name,omitempty"`
	Label    string         `json:"label"` // "default" when the report has none
	Params   map[string]any `json:"params"`
	Result   *string        `json:"result"` // nil: did not run
	BuildURL string         `json:"build_url"`
	Error    string         `json:"error"`
	// NoReport: a QA job of the run that left no report, so nothing is known
	// about its builds: only Job, JobURL, Project and Error are set. It counts
	// as not run.
	NoReport bool   `json:"no_report,omitempty"`
	Job      string `json:"job"`     // GitHub job name, from qa-job.txt
	JobURL   string `json:"job_url"` // set for builds that did not run
}

// NotRun reports whether the build never ran.
func (b Build) NotRun() bool { return b.Result == nil }

// Failed reports whether the build ran and did not succeed.
func (b Build) Failed() bool { return b.Result != nil && *b.Result != "SUCCESS" }

// JobState is a GitHub job of an unfinished run.
type JobState struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	URL        string `json:"url"`
	JenkinsURL string `json:"jenkins_url"`
}

// Run is one nightly QA workflow run.
type Run struct {
	ID               int64
	Attempt          int
	URL, Event       string
	Status           string // GitHub: queued|in_progress|completed|...
	Conclusion       string
	StartedAt        time.Time  // first attempt's start
	FinishedAt       *time.Time // first attempt's end for a re-run; nil while a first attempt runs
	AttemptStartedAt time.Time
	Builds           []Build
	JobsStarted      bool // unfinished runs: a job of the current attempt has begun
	JobsStartedAt    *time.Time
	Jobs             []JobState // unfinished runs: jobs named JobPrefix...
}

// BuildInfo is what Jenkins said about one build.
type BuildInfo = store.QAJenkinsBuild

// Key identifies "the same build" across runs. Name is the qa entry's name:
// entries of one block that share a pipeline (the ubi8/ubi9/ubi10 container
// lanes, the pg_tde upgrade types) differ only by it.
type Key struct {
	Pipeline  string `json:"pipeline"`
	Project   string `json:"project"`
	Component string `json:"component"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	OldMajor  string `json:"old_major"`
}
