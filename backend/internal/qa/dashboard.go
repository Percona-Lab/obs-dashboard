package qa

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/percona/obs-dashboard/internal/store"
)

// Input is everything Compute needs. Compute does no I/O and does not read
// the clock.
type Input struct {
	Runs     []Run                // newest StartedAt first, finished and unfinished
	Info     map[string]BuildInfo // by build URL
	Marks    []store.QAKnownFailure
	Schedule map[string]string // "mon".."sun" -> major
	Warnings []string
	Now      time.Time
	// RefreshedAt is the last successful refresh; nil before the first.
	RefreshedAt *time.Time
	TicketURL   string // contains "{ticket}"
}

// Dashboard is the JSON the QA tab shows.
type Dashboard struct {
	Enabled      bool                   `json:"enabled"`
	GeneratedAt  time.Time              `json:"generated_at"`
	RefreshedAt  *time.Time             `json:"refreshed_at"` // last successful refresh, null before the first
	Schedule     []ScheduleDay          `json:"schedule"`     // mon..sun order, only days present
	Warnings     []string               `json:"warnings"`
	Active       []ActiveRun            `json:"active"`
	Majors       []MajorRow             `json:"majors"`
	Failures     []Failure              `json:"failures"` // NEW first, then major descending
	Details      map[string]MajorDetail `json:"details"`
	PassingMarks []PassingMark          `json:"passing_marks"`
	// UnseenMarks match no build of any major's last completed run: their
	// qa entry was renamed or removed. Listed so they can be cleared.
	UnseenMarks []PassingMark `json:"unseen_marks"`
}

type ScheduleDay struct {
	Day   string `json:"day"`
	Major string `json:"major"`
}

type RunDot struct {
	StartedAt time.Time `json:"started_at"`
	Kind      string    `json:"kind"`   // pass|known|fail|running|queued|skipped|error
	Manual    bool      `json:"manual"` // event != "schedule"
	URL       string    `json:"url"`
}

type ActiveRun struct {
	Majors  []string   `json:"majors"`
	URL     string     `json:"url"`
	Queued  bool       `json:"queued"`
	Rerun   bool       `json:"rerun"`
	Since   time.Time  `json:"since"`
	Done    int        `json:"done"`
	Total   int        `json:"total"`
	Failing int        `json:"failing"`
	Jobs    []JobState `json:"jobs"`
}

type MajorRow struct {
	Major       string     `json:"major"`
	Status      string     `json:"status"` // pass|known|fail|running|queued|none
	Failing     int        `json:"failing"`
	New         int        `json:"new"`
	Total       int        `json:"total"`
	NotRun      int        `json:"not_run"`
	JobsDone    int        `json:"jobs_done"`  // while running: the active run's finished QA jobs
	JobsTotal   int        `json:"jobs_total"` // while running: all of its QA jobs
	LastRunAt   *time.Time `json:"last_run_at"`
	LastRunURL  string     `json:"last_run_url"`
	LatestNight *RunDot    `json:"latest_night"` // newest night when it ran no build
	RuntimeS    *float64   `json:"runtime_s"`
	MedianS     *float64   `json:"median_s"`
	Slow        bool       `json:"slow"`
	SlowPct     int        `json:"slow_pct"`
	Runs        []RunDot   `json:"runs"` // newest first, at most RunsShown
}

type Failure struct {
	Major           string     `json:"major"`
	Key             Key        `json:"key"`
	Title           string     `json:"title"` // the mark's title, else Title(build)
	BuildTitle      string     `json:"build_title"`
	Project         string     `json:"project"`
	New             bool       `json:"new"`
	Markable        bool       `json:"markable"` // false: its report has no entry names, see Build.NoName
	MarkID          int64      `json:"mark_id"`  // 0 when New
	Ticket          string     `json:"ticket"`
	TicketURL       string     `json:"ticket_url"`
	AllMajors       bool       `json:"all_majors"`
	FailedPlatforms []string   `json:"failed_platforms"`
	PlatformCount   int        `json:"platform_count"` // len(PlatformsOf), 0 if unknown
	PlatformState   string     `json:"platform_state"` // known|unknown|outside|missing
	Since           *time.Time `json:"since"`
	SinceRuns       int        `json:"since_runs"`
	BuildURL        string     `json:"build_url"`
}

type MajorDetail struct {
	Major         string        `json:"major"`
	LastRunAt     *time.Time    `json:"last_run_at"`
	LastRunEndAt  *time.Time    `json:"last_run_end_at"`
	LastRunManual bool          `json:"last_run_manual"`
	Failing       int           `json:"failing"`
	New           int           `json:"new"`
	KnownTickets  []string      `json:"known_tickets"`
	Total         int           `json:"total"`
	NotRun        []NotRunBuild `json:"not_run"`
	RuntimeS      *float64      `json:"runtime_s"`
	MedianS       *float64      `json:"median_s"`
	Slow          bool          `json:"slow"`
	SlowPct       int           `json:"slow_pct"`
	Slowest       *SlowBuild    `json:"slowest"`
	Runtimes      []Runtime     `json:"runtimes"` // oldest first, completed runs
	FailingBuilds []Failure     `json:"failing_builds"`
	Projects      []string      `json:"projects"`
}

type NotRunBuild struct {
	Label    string `json:"label"`
	Pipeline string `json:"pipeline"`
	Error    string `json:"error"`
	JobURL   string `json:"job_url"`
}

type SlowBuild struct {
	Name      string   `json:"name"`
	DurationS float64  `json:"duration_s"`
	UsualS    *float64 `json:"usual_s"`
}

type Runtime struct {
	StartedAt time.Time `json:"started_at"`
	Manual    bool      `json:"manual"`
	Seconds   float64   `json:"seconds"`
	Slow      bool      `json:"slow"`
}

type PassingMark struct {
	MarkID      int64  `json:"mark_id"`
	Ticket      string `json:"ticket"`
	TicketURL   string `json:"ticket_url"`
	Title       string `json:"title"`
	BuildTitle  string `json:"build_title"`
	AllMajors   bool   `json:"all_majors"`
	PassingRuns int    `json:"passing_runs"`
}

var weekdays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// majorRun is a run seen from one major: only that major's builds.
type majorRun struct {
	Run
	builds []Build
}

// isQueued: not started yet. GitHub reports a working run as queued whenever
// its next jobs wait for a runner, so a run counts as queued only while none
// of its current attempt's jobs has started.
func isQueued(r Run) bool {
	switch r.Status {
	case "queued", "waiting", "requested", "pending":
		return !r.JobsStarted
	}
	return false
}

// hasResults: finished with builds, or a re-run (queued or running) of a
// finished attempt, whose results stand until the re-run replaces them.
func hasResults(r majorRun) bool {
	if r.Status == "completed" {
		return len(r.builds) > 0
	}
	return r.Attempt > 1 && len(r.builds) > 0 && r.FinishedAt != nil
}

// noBuilds: a finished run without QA builds, a scheduled night skipped
// because nothing changed (it succeeds) or a run that failed before Jenkins.
func noBuilds(r majorRun) bool { return r.Status == "completed" && len(r.builds) == 0 }

// runSeconds is from the run's start to its end; false while it hasn't ended.
func runSeconds(r majorRun) (float64, bool) {
	if r.FinishedAt == nil {
		return 0, false
	}
	return r.FinishedAt.Sub(r.StartedAt).Seconds(), true
}

func passed(b Build) bool { return b.Result != nil && *b.Result == "SUCCESS" }

func failedBuilds(builds []Build) []Build {
	var out []Build
	for _, b := range builds {
		if b.Failed() {
			out = append(out, b)
		}
	}
	return out
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func ptr[T any](v T) *T { return &v }

func majorNum(m string) int {
	n, err := strconv.Atoi(m)
	if err != nil {
		return -1
	}
	return n
}

func jobCounts(r Run) (done, total, failing int) {
	for _, j := range r.Jobs {
		if j.Status == "completed" {
			done++
		}
		if j.Conclusion == "failure" {
			failing++
		}
	}
	return done, len(r.Jobs), failing
}

// Compute turns the collected runs, Jenkins details, known-failure marks and
// the schedule into what the QA tab shows.
func Compute(in Input) Dashboard {
	d := Dashboard{
		Enabled:      true,
		GeneratedAt:  in.Now,
		RefreshedAt:  in.RefreshedAt,
		Schedule:     []ScheduleDay{},
		Warnings:     append([]string{}, in.Warnings...),
		Active:       []ActiveRun{},
		Majors:       []MajorRow{},
		Failures:     []Failure{},
		Details:      map[string]MajorDetail{},
		PassingMarks: []PassingMark{},
		UnseenMarks:  []PassingMark{},
	}
	for _, day := range weekdays {
		if m, ok := in.Schedule[day]; ok {
			d.Schedule = append(d.Schedule, ScheduleDay{Day: day, Major: m})
		}
	}

	// The majors are the schedule's and those found in the runs.
	set := map[string]bool{}
	for _, m := range in.Schedule {
		if m != "" {
			set[m] = true
		}
	}
	for _, r := range in.Runs {
		for _, b := range r.Builds {
			if m := MajorOf(b.Params, b.Label); m != "" {
				set[m] = true
			}
		}
	}
	majors := make([]string, 0, len(set))
	for m := range set {
		majors = append(majors, m)
	}
	sort.Slice(majors, func(i, j int) bool {
		if a, b := majorNum(majors[i]), majorNum(majors[j]); a != b {
			return a > b
		}
		return majors[i] > majors[j]
	})

	perMajor := map[string][]majorRun{}
	for _, r := range in.Runs {
		if r.Status == "completed" && len(r.Builds) == 0 {
			// a scheduled night that ran nothing: the schedule says its major
			if r.Event == "schedule" {
				if m := in.Schedule[weekdays[(int(r.StartedAt.UTC().Weekday())+6)%7]]; set[m] {
					perMajor[m] = append(perMajor[m], majorRun{Run: r})
				}
			}
			continue
		}
		groups := map[string][]Build{}
		var orphans []Build // jobs without a report, of a project that names no major
		for _, b := range r.Builds {
			if m := MajorOf(b.Params, b.Label); m != "" {
				groups[m] = append(groups[m], b)
			} else if b.NoReport {
				orphans = append(orphans, b)
			}
		}
		if len(groups) == 0 && len(orphans) > 0 && r.Event == "schedule" {
			// every job died: the schedule says the night's major
			if m := in.Schedule[weekdays[(int(r.StartedAt.UTC().Weekday())+6)%7]]; set[m] {
				groups[m] = nil
			}
		}
		for m := range groups {
			groups[m] = append(groups[m], orphans...)
		}
		if r.Status != "completed" && len(r.Builds) == 0 && r.Event == "schedule" {
			// a scheduled night that has just started: no report yet, so the
			// schedule says its major
			if m := in.Schedule[weekdays[(int(r.StartedAt.UTC().Weekday())+6)%7]]; set[m] {
				groups[m] = []Build{}
			}
		}
		for _, m := range majors {
			if g, ok := groups[m]; ok {
				perMajor[m] = append(perMajor[m], majorRun{Run: r, builds: g})
			}
		}
		if r.Status != "completed" {
			// Every unfinished nightly, not just the newest: one started by
			// hand can run while the scheduled one waits behind it.
			queued := isQueued(r)
			since := r.StartedAt
			if !r.AttemptStartedAt.IsZero() {
				since = r.AttemptStartedAt
			}
			if !queued && r.JobsStartedAt != nil {
				since = *r.JobsStartedAt
			}
			done, total, failing := jobCounts(r)
			ms := []string{}
			for _, m := range majors {
				if _, ok := groups[m]; ok {
					ms = append(ms, m)
				}
			}
			d.Active = append(d.Active, ActiveRun{
				Majors: ms, URL: r.URL, Queued: queued, Rerun: r.Attempt > 1, Since: since,
				Done: done, Total: total, Failing: failing,
				Jobs: append([]JobState{}, r.Jobs...),
			})
		}
	}

	ticketURL := func(ticket string) string {
		return strings.ReplaceAll(in.TicketURL, "{ticket}", ticket)
	}
	runKind := func(r majorRun, major string) string {
		if r.Status != "completed" {
			if isQueued(r.Run) {
				return "queued"
			}
			return "running"
		}
		if noBuilds(r) {
			if r.Conclusion == "success" {
				return "skipped"
			}
			return "error"
		}
		failed := failedBuilds(r.builds)
		if len(failed) == 0 {
			return "pass"
		}
		for _, b := range failed {
			if MatchMark(KeyOf(b), major, in.Marks) == nil {
				return "fail"
			}
		}
		return "known"
	}
	dot := func(r majorRun, major string) RunDot {
		return RunDot{StartedAt: r.StartedAt, Kind: runKind(r, major), Manual: r.Event != "schedule", URL: r.URL}
	}

	completedOf := map[string][]majorRun{}
	for _, m := range majors {
		mruns := perMajor[m]
		if len(mruns) == 0 {
			d.Majors = append(d.Majors, MajorRow{Major: m, Status: "none", Runs: []RunDot{}})
			continue
		}
		var completed []majorRun
		for _, r := range mruns {
			if hasResults(r) {
				completed = append(completed, r)
			}
		}
		completedOf[m] = completed
		shown := completed
		if len(shown) > RunsShown {
			shown = shown[:RunsShown]
		}
		var last *majorRun
		if len(completed) > 0 {
			last = &completed[0]
		}
		var durations []float64
		for _, r := range shown {
			if s, ok := runSeconds(r); ok {
				durations = append(durations, s)
			}
		}
		var medianS, lastS *float64
		slow, slowPct := false, 0
		if len(durations) > 0 {
			medianS = ptr(median(durations))
			lastS = ptr(durations[0])
			if *medianS > 0 && *lastS > 0 && *lastS >= SlowFactor**medianS {
				slow = true
				slowPct = int(math.Round((*lastS / *medianS - 1) * 100))
			}
		}

		var failing, fresh []Build
		var total, notRun int
		if last != nil {
			failing = failedBuilds(last.builds)
			for _, b := range failing {
				if MatchMark(KeyOf(b), m, in.Marks) == nil {
					fresh = append(fresh, b)
				}
			}
			for _, b := range last.builds {
				if b.NotRun() {
					notRun++
				} else {
					total++
				}
			}
		}
		var active *majorRun
		unfinished := false
		for i := range mruns {
			if mruns[i].Status != "completed" {
				unfinished = true
				if active == nil && !isQueued(mruns[i].Run) {
					active = &mruns[i]
				}
			}
		}
		status := "pass"
		switch {
		case active != nil:
			status = "running"
		case unfinished:
			status = "queued"
		case last == nil:
			status = "none"
		case len(fresh) > 0:
			status = "fail"
		case len(failing) > 0:
			status = "known"
		}

		row := MajorRow{
			Major: m, Status: status, Failing: len(failing), New: len(fresh),
			Total: total, NotRun: notRun, RuntimeS: lastS, MedianS: medianS,
			Slow: slow, SlowPct: slowPct, Runs: []RunDot{},
		}
		if last != nil {
			row.LastRunAt = ptr(last.StartedAt)
			row.LastRunURL = last.URL
		}
		if noBuilds(mruns[0]) {
			row.LatestNight = ptr(dot(mruns[0], m))
		}
		for i, r := range mruns {
			if i >= RunsShown {
				break
			}
			row.Runs = append(row.Runs, dot(r, m))
		}
		if active != nil {
			row.JobsDone, row.JobsTotal, _ = jobCounts(active.Run)
		}
		d.Majors = append(d.Majors, row)

		// failing now, with "failing since"
		failingOut := []Failure{}
		for _, b := range failing {
			key := KeyOf(b)
			var since *time.Time
			count := 0
			for _, r := range completed {
				var same *Build
				for i := range r.builds {
					if KeyOf(r.builds[i]) == key {
						same = &r.builds[i]
						break
					}
				}
				if same == nil {
					continue // not part of that run (e.g. a narrower manual run)
				}
				if !same.Failed() {
					break
				}
				since, count = ptr(r.StartedAt), count+1
			}
			f := Failure{
				Major: m, Key: key, Title: Title(b), BuildTitle: Title(b), Project: ProjectOf(b),
				New: true, Markable: !b.NoName, FailedPlatforms: []string{}, PlatformCount: len(PlatformsOf(b.Params)),
				Since: since, SinceRuns: count, BuildURL: b.BuildURL,
			}
			if mark := MatchMark(key, m, in.Marks); mark != nil {
				f.New, f.MarkID, f.Ticket, f.TicketURL, f.AllMajors = false, mark.ID, mark.Ticket, ticketURL(mark.Ticket), mark.AllMajors
				if mark.Title != "" {
					f.Title = mark.Title
				}
			}
			info, haveInfo := in.Info[b.BuildURL]
			switch {
			case haveInfo && info.Missing:
				f.PlatformState = "missing"
			case !haveInfo || info.FailedPlatforms == nil:
				f.PlatformState = "unknown"
			case len(*info.FailedPlatforms) == 0:
				f.PlatformState = "outside"
			default:
				f.PlatformState = "known"
				f.FailedPlatforms = append(f.FailedPlatforms, *info.FailedPlatforms...)
			}
			failingOut = append(failingOut, f)
		}
		d.Failures = append(d.Failures, failingOut...)

		// detail: run times, slowest build, builds that did not run
		det := MajorDetail{
			Major: m, Failing: len(failing), New: len(fresh), Total: row.Total,
			NotRun: []NotRunBuild{}, RuntimeS: lastS, MedianS: medianS, Slow: slow, SlowPct: slowPct,
			Runtimes: []Runtime{}, FailingBuilds: failingOut, KnownTickets: []string{},
		}
		tickets := map[string]bool{}
		for _, f := range failingOut {
			if f.Ticket != "" && !tickets[f.Ticket] {
				tickets[f.Ticket] = true
				det.KnownTickets = append(det.KnownTickets, f.Ticket)
			}
		}
		sort.Strings(det.KnownTickets)
		for i := len(shown) - 1; i >= 0; i-- {
			if s, ok := runSeconds(shown[i]); ok {
				det.Runtimes = append(det.Runtimes, Runtime{
					StartedAt: shown[i].StartedAt, Manual: shown[i].Event != "schedule", Seconds: s,
					Slow: medianS != nil && *medianS > 0 && s > 0 && s >= SlowFactor**medianS,
				})
			}
		}
		var projectBuilds []Build
		for _, r := range shown {
			projectBuilds = append(projectBuilds, r.builds...)
		}
		det.Projects = append([]string{}, MainProjects(projectBuilds, m)...)
		if last != nil {
			det.LastRunAt = ptr(last.StartedAt)
			det.LastRunEndAt = last.FinishedAt
			det.LastRunManual = last.Event != "schedule"
			var slowest *Build
			slowestS := 0.0
			for i, b := range last.builds {
				if s := in.Info[b.BuildURL].DurationS; s > 0 && (slowest == nil || s > slowestS) {
					slowest, slowestS = &last.builds[i], s
				}
				if b.NotRun() {
					jobURL := b.JobURL
					if jobURL == "" {
						jobURL = last.URL
					}
					nr := NotRunBuild{Label: labelOrDefault(b), Pipeline: b.Pipeline, Error: b.Error, JobURL: jobURL}
					if b.NoReport {
						// nothing is known but the job: show its name
						nr.Pipeline, nr.Label = strings.TrimSpace(strings.TrimPrefix(b.Job, JobPrefix)), ""
					}
					det.NotRun = append(det.NotRun, nr)
				}
			}
			if slowest != nil {
				sb := &SlowBuild{Name: Title(*slowest), DurationS: slowestS}
				var usual []float64
				for i := 1; i < len(shown); i++ {
					for _, x := range shown[i].builds {
						if s := in.Info[x.BuildURL].DurationS; s > 0 && KeyOf(x) == KeyOf(*slowest) {
							usual = append(usual, s)
						}
					}
				}
				if len(usual) > 0 {
					sb.UsualS = ptr(median(usual))
				}
				det.Slowest = sb
			}
		}
		d.Details[m] = det
	}

	// majors are in descending order, so a stable sort by "new" is enough
	sort.SliceStable(d.Failures, func(i, j int) bool { return d.Failures[i].New && !d.Failures[j].New })

	d.PassingMarks, d.UnseenMarks = passingMarks(in, majors, completedOf, ticketURL)
	return d
}

// passingMarks lists the marks that no longer match a failing build: over the
// last completed run of every major, no build the mark matches failed and at
// least one passed.
//
// The second list is the marks that match no build at all there, run or not.
func passingMarks(in Input, majors []string, completedOf map[string][]majorRun, ticketURL func(string) string) (passing, unseen []PassingMark) {
	out := []PassingMark{}
	unseen = []PassingMark{}
	for _, mark := range in.Marks {
		one := []store.QAKnownFailure{mark}
		matches := func(b Build, major string) bool {
			return MatchMark(KeyOf(b), major, one) != nil
		}
		ok, anyPassed, seen, gaps := true, false, false, false
		minRuns := -1
		buildTitle := ""
		for _, m := range majors {
			runs := completedOf[m]
			if len(runs) == 0 {
				continue
			}
			passedHere := false
			for _, b := range runs[0].builds {
				if b.NoReport && (mark.AllMajors || mark.Major == m) {
					// The mark's build may be one of this job's: its absence
					// says nothing.
					gaps = true
				}
				if !matches(b, m) {
					continue
				}
				seen = true
				if b.NotRun() {
					continue
				}
				if b.Failed() {
					ok = false
				} else if passed(b) {
					passedHere = true
					if buildTitle == "" {
						buildTitle = Title(b)
					}
				}
			}
			if !passedHere {
				continue
			}
			anyPassed = true
			count := 0
		walk:
			for _, r := range runs {
				ran := false
				for _, b := range r.builds {
					if b.NotRun() || !matches(b, m) {
						continue
					}
					if b.Failed() {
						break walk
					}
					ran = true
				}
				if ran {
					count++
				}
			}
			if minRuns < 0 || count < minRuns {
				minRuns = count
			}
		}
		if !seen && gaps {
			continue
		}
		if !seen {
			parts := []string{mark.Pipeline}
			for _, p := range []string{strings.TrimPrefix(mark.Component, "percona-"), mark.Name, mark.Label} {
				if p != "" && p != "default" {
					parts = append(parts, p)
				}
			}
			unseen = append(unseen, PassingMark{
				MarkID: mark.ID, Ticket: mark.Ticket, TicketURL: ticketURL(mark.Ticket),
				Title: mark.Title, BuildTitle: strings.Join(parts, " · "), AllMajors: mark.AllMajors,
			})
			continue
		}
		if !ok || !anyPassed {
			continue
		}
		title := mark.Title
		if title == "" {
			title = buildTitle
		}
		out = append(out, PassingMark{
			MarkID: mark.ID, Ticket: mark.Ticket, TicketURL: ticketURL(mark.Ticket),
			Title: title, BuildTitle: buildTitle, AllMajors: mark.AllMajors,
			PassingRuns: minRuns,
		})
	}
	return out, unseen
}
