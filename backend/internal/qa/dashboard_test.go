package qa

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/percona/obs-dashboard/internal/store"
)

var testNow = time.Date(2026, 11, 10, 2, 38, 0, 0, time.UTC)

const testTicketURL = "https://perconadev.atlassian.net/browse/{ticket}"

func str(s string) *string { return &s }

// cb is a build of a Jenkins job; result "" means the build did not run.
func cb(pipeline, result, label string, params map[string]any) Build {
	p := map[string]any{"VERSION": "ppg-18.6"}
	for k, v := range params {
		p[k] = v
	}
	b := Build{
		Pipeline: pipeline,
		Label:    label,
		Params:   p,
		BuildURL: "https://jenkins/job/" + pipeline + "/1/",
	}
	if label == "" {
		b.Label = "default"
	}
	if m := MajorOf(p, ""); m != "" {
		b.Project = "isv:percona:ppg:staging:" + m
	}
	if result != "" {
		b.Result = str(result)
	}
	return b
}

func withURL(b Build, url string) Build { b.BuildURL = url; return b }

// day makes a time on the given day of November 2026 at the hour.
func day(d, hour int) time.Time { return time.Date(2026, 11, d, hour, 0, 0, 0, time.UTC) }

// crun is a finished nightly that started on the given day at 02:00 and took
// 60 minutes.
func crun(id int64, d int, builds ...Build) Run {
	start := day(d, 2)
	end := start.Add(time.Hour)
	return Run{
		ID: id, Attempt: 1, URL: "https://github/run/" + itoa(id), Event: "schedule",
		Status: "completed", Conclusion: "success",
		StartedAt: start, FinishedAt: &end, AttemptStartedAt: start,
		Builds: builds,
	}
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func minutes(r Run, m int) Run {
	end := r.StartedAt.Add(time.Duration(m) * time.Minute)
	r.FinishedAt = &end
	return r
}

func unfinished(r Run, status string) Run {
	r.Status = status
	r.Conclusion = ""
	r.FinishedAt = nil
	return r
}

// markOf is the this-major mark for the build; allMajors marks every major.
func markOf(id int64, b Build, ticket string, allMajors bool) store.QAKnownFailure {
	k := KeyOf(b)
	m := store.QAKnownFailure{
		ID: id, Pipeline: k.Pipeline, Project: k.Project, Component: k.Component,
		Name: k.Name, Label: k.Label, OldMajor: k.OldMajor, Major: MajorOf(b.Params, b.Label),
		Ticket: ticket, Title: "title " + ticket, MarkedBy: "ana",
	}
	if allMajors {
		m.AllMajors = true
		m.OldMajor = ""
		m.Major = ""
		m.Project = WildcardProject(k.Project, MajorOf(b.Params, b.Label))
	}
	return m
}

func compute(runs []Run, marks []store.QAKnownFailure, info map[string]BuildInfo, schedule map[string]string) Dashboard {
	return Compute(Input{
		Runs: runs, Info: info, Marks: marks, Schedule: schedule,
		Now: testNow, TicketURL: testTicketURL,
	})
}

func rowOf(t *testing.T, d Dashboard, major string) MajorRow {
	t.Helper()
	for _, m := range d.Majors {
		if m.Major == major {
			return m
		}
	}
	t.Fatalf("no row for major %s in %+v", major, d.Majors)
	return MajorRow{}
}

func kinds(dots []RunDot) []string {
	out := []string{}
	for _, d := range dots {
		out = append(out, d.Kind)
	}
	return out
}

func TestComputeStatusesFailingSinceAndPartialManualRuns(t *testing.T) {
	up := cb("ppg-upgrade-parallel", "FAILURE", "SCENARIO=pg-18-minor-upgrade", nil)
	upOK := cb("ppg-upgrade-parallel", "SUCCESS", "SCENARIO=pg-18-minor-upgrade", nil)
	manual := crun(4, 4, cb("tde-parallel", "SUCCESS", "", nil))
	manual.Event = "workflow_dispatch"
	runs := []Run{
		crun(5, 6, up, cb("tde-parallel", "FAILURE", "", nil)),
		manual, // a manual run of tde-parallel only: no upgrade build in it
		crun(3, 3, up, cb("tde-parallel", "SUCCESS", "", nil)),
		crun(2, 2, upOK, cb("tde-parallel", "SUCCESS", "", nil)),
	}
	marks := []store.QAKnownFailure{markOf(1, up, "PG-1", false)}
	d := compute(runs, marks, nil, nil)

	r := rowOf(t, d, "18")
	if r.Status != "fail" || r.Failing != 2 || r.New != 1 || r.Total != 2 {
		t.Errorf("row = %s failing %d new %d total %d", r.Status, r.Failing, r.New, r.Total)
	}
	// newest first; the manual run of 4 Nov is part of the history, flagged
	if got, want := kinds(r.Runs), []string{"fail", "pass", "known", "pass"}; !reflect.DeepEqual(got, want) {
		t.Errorf("run kinds = %v, want %v", got, want)
	}
	if !r.Runs[1].Manual || r.Runs[0].Manual {
		t.Errorf("manual flags = %v %v", r.Runs[0].Manual, r.Runs[1].Manual)
	}
	byTicket := map[string]Failure{}
	for _, f := range d.Failures {
		byTicket[f.Ticket] = f
	}
	// the upgrade failed on 3 and 6 Nov; the manual run on 4 Nov didn't include it
	known := byTicket["PG-1"]
	if known.Since == nil || !known.Since.Equal(day(3, 2)) || known.SinceRuns != 2 {
		t.Errorf("known since = %v, %d runs", known.Since, known.SinceRuns)
	}
	fresh := byTicket[""]
	if fresh.Since == nil || !fresh.Since.Equal(day(6, 2)) || fresh.SinceRuns != 1 || !fresh.New {
		t.Errorf("new failure = %+v", fresh)
	}
	if !d.Failures[0].New {
		t.Error("new failures come first")
	}
	if known.MarkID != 1 || fresh.MarkID != 0 {
		t.Errorf("mark ids = %d, %d", known.MarkID, fresh.MarkID)
	}
}

func TestComputeMajorsWithoutRunsAndOnlyKnownFailures(t *testing.T) {
	b := withURL(cb("ppg-upgrade-parallel", "FAILURE", "SCENARIO=pg-17-minor-upgrade", map[string]any{"VERSION": "ppg-17.11"}), "u")
	d := compute([]Run{crun(1, 5, b)}, []store.QAKnownFailure{markOf(1, b, "PG-1", false)}, nil,
		map[string]string{"mon": "14", "thu": "17"})
	if rowOf(t, d, "17").Status != "known" || rowOf(t, d, "14").Status != "none" {
		t.Errorf("rows = %+v", d.Majors)
	}
	if len(rowOf(t, d, "14").Runs) != 0 {
		t.Error("a major without runs has no dots")
	}
	if _, ok := d.Details["14"]; ok {
		t.Error("a major without runs has no detail")
	}
}

func TestComputeSlowRunFlaggedAgainstMedian(t *testing.T) {
	mk := func(last int) []Run {
		var runs []Run
		for i, m := range []int{last, 60, 62, 58, 61} {
			runs = append(runs, minutes(crun(int64(i), 10-i, cb("tde-parallel", "SUCCESS", "", nil)), m))
		}
		return runs
	}
	r := rowOf(t, compute(mk(95), nil, nil, nil), "18")
	if !r.Slow || r.RuntimeS == nil || *r.RuntimeS != 95*60 || r.MedianS == nil || *r.MedianS != 61*60 {
		t.Errorf("slow = %v runtime %v median %v", r.Slow, r.RuntimeS, r.MedianS)
	}
	if r.SlowPct != 56 { // 95/61 - 1
		t.Errorf("slow_pct = %d", r.SlowPct)
	}
	r = rowOf(t, compute(mk(80), nil, nil, nil), "18")
	if r.Slow || r.SlowPct != 0 { // 80 < 1.5 * 61
		t.Errorf("slow = %v pct %d", r.Slow, r.SlowPct)
	}
}

func TestComputeRunningRunProgress(t *testing.T) {
	b := cb("tde-parallel", "SUCCESS", "", map[string]any{"VERSION": "ppg-15.19"})
	running := unfinished(crun(9, 10, b), "in_progress")
	running.Jobs = []JobState{{Name: "a", Status: "completed", Conclusion: "failure"}, {Name: "b", Status: "completed", Conclusion: "success"}, {Name: "c", Status: "in_progress"}}
	d := compute([]Run{running, crun(1, 3, b)}, nil, nil, nil)
	if len(d.Active) != 1 || !reflect.DeepEqual(d.Active[0].Majors, []string{"15"}) {
		t.Fatalf("active = %+v", d.Active)
	}
	a := d.Active[0]
	if a.Done != 2 || a.Total != 3 || a.Failing != 1 || a.Queued || len(a.Jobs) != 3 {
		t.Errorf("active = %+v", a)
	}
	r := rowOf(t, d, "15")
	if r.Status != "running" || r.Total != 1 || r.JobsDone != 2 || r.JobsTotal != 3 {
		t.Errorf("row = %s total %d jobs %d/%d", r.Status, r.Total, r.JobsDone, r.JobsTotal)
	}
	if det := d.Details["15"]; det.Total != 1 {
		t.Errorf("detail total = %d, want last night's 1", det.Total)
	}
	if r.Runs[0].Kind != "running" {
		t.Errorf("dots = %v", kinds(r.Runs))
	}
}

func TestComputeOnlyFailingPlatformsAreShown(t *testing.T) {
	url := "https://jenkins/x/7/"
	failure := func(info map[string]BuildInfo) Failure {
		b := withURL(cb("tde-parallel", "FAILURE", "", map[string]any{"PLATFORMS": []string{"ol-8", "rhel-9", "debian-12"}}), url)
		return compute([]Run{crun(1, 6, b)}, nil, info, nil).Failures[0]
	}
	list := func(s ...string) *[]string { return &s }

	f := failure(map[string]BuildInfo{url: {URL: url, DurationS: 600, FailedPlatforms: list("ol-8")}})
	if !reflect.DeepEqual(f.FailedPlatforms, []string{"ol-8"}) || f.PlatformCount != 3 || f.PlatformState != "known" || f.BuildURL != url {
		t.Errorf("known = %+v", f)
	}
	f = failure(nil) // no Jenkins data: say so, don't list every tested platform
	if f.FailedPlatforms == nil || len(f.FailedPlatforms) != 0 || f.PlatformState != "unknown" {
		t.Errorf("unknown = %+v", f)
	}
	f = failure(map[string]BuildInfo{url: {URL: url, DurationS: 600}}) // info without platforms
	if f.PlatformState != "unknown" {
		t.Errorf("nil platforms: %s", f.PlatformState)
	}
	f = failure(map[string]BuildInfo{url: {URL: url, FailedPlatforms: list()}}) // failed in no platform's stage
	if f.PlatformState != "outside" || len(f.FailedPlatforms) != 0 {
		t.Errorf("outside = %+v", f)
	}
	f = failure(map[string]BuildInfo{url: {URL: url, Missing: true}})
	if f.PlatformState != "missing" {
		t.Errorf("missing = %+v", f)
	}
}

func TestComputeKnownFailuresLinkToTheirTicket(t *testing.T) {
	up := cb("ppg-upgrade-parallel", "FAILURE", "SCENARIO=pg-18-minor-upgrade", nil)
	tde := cb("tde-parallel", "FAILURE", "", nil)
	pgsm := cb("pgsm-parallel", "FAILURE", "", nil)
	marks := []store.QAKnownFailure{markOf(1, up, "PG-1", false), markOf(2, tde, "GH-7", true)}
	d := compute([]Run{crun(1, 6, up, tde, pgsm)}, marks, nil, nil)
	urls := map[string]string{}
	for _, f := range d.Failures {
		urls[f.Ticket] = f.TicketURL
	}
	want := map[string]string{
		"PG-1": "https://perconadev.atlassian.net/browse/PG-1",
		"GH-7": "https://perconadev.atlassian.net/browse/GH-7",
		"":     "", // a new failure has no ticket
	}
	if !reflect.DeepEqual(urls, want) {
		t.Errorf("urls = %v", urls)
	}
	for _, f := range d.Failures {
		if f.Ticket == "GH-7" && (!f.AllMajors || f.Title != "title GH-7") {
			t.Errorf("all-majors mark failure = %+v", f)
		}
		if f.Ticket == "" && f.Title != Title(pgsm) {
			t.Errorf("a new failure is titled by its build: %q", f.Title)
		}
	}
}

func TestComputeQueuedRerunIsNotRunning(t *testing.T) {
	// PG 17's nightly runs while a re-run of PG 15's (failed jobs) waits.
	pg15 := unfinished(crun(1, 10, cb("tde-parallel", "FAILURE", "", map[string]any{"VERSION": "ppg-15.20"})), "queued")
	end := day(10, 3)
	pg15.FinishedAt = &end // the first attempt's end
	pg15.Attempt = 2
	pg15.AttemptStartedAt = time.Date(2026, 11, 11, 5, 50, 0, 0, time.UTC)
	pg17 := unfinished(crun(2, 11, cb("tde-parallel", "SUCCESS", "", map[string]any{"VERSION": "ppg-17.12"})), "in_progress")
	pg17.AttemptStartedAt = time.Date(2026, 11, 11, 2, 0, 0, 0, time.UTC)
	pg17.JobsStarted = true
	jobsStart := time.Date(2026, 11, 11, 2, 5, 0, 0, time.UTC)
	pg17.JobsStartedAt = &jobsStart

	d := compute([]Run{pg17, pg15}, nil, nil, nil)
	if len(d.Active) != 2 {
		t.Fatalf("active = %+v", d.Active)
	}
	a17, a15 := d.Active[0], d.Active[1]
	if !reflect.DeepEqual(a17.Majors, []string{"17"}) || a17.Queued || !a17.Since.Equal(jobsStart) || a17.Rerun {
		t.Errorf("running = %+v", a17)
	}
	if !reflect.DeepEqual(a15.Majors, []string{"15"}) || !a15.Queued || !a15.Rerun || !a15.Since.Equal(pg15.AttemptStartedAt) {
		t.Errorf("queued rerun = %+v", a15)
	}
	r := rowOf(t, d, "15")
	if r.Status != "queued" || r.Runs[0].Kind != "queued" {
		t.Errorf("row = %s %v", r.Status, kinds(r.Runs))
	}
}

func TestComputeUnfinishedRunHasNoMajorUntilItsBuildsReport(t *testing.T) {
	q := unfinished(crun(5, 10), "queued")
	d := compute([]Run{q}, nil, nil, nil)
	if len(d.Active) != 1 || !d.Active[0].Queued || len(d.Active[0].Majors) != 0 || d.Active[0].Majors == nil {
		t.Errorf("active = %+v", d.Active)
	}
	for _, m := range d.Majors {
		if m.Status != "none" {
			t.Errorf("row %s = %s", m.Major, m.Status)
		}
	}
}

func TestComputeRerunKeepsItsEarlierResultsWhileQueued(t *testing.T) {
	b15 := map[string]any{"VERSION": "ppg-15.20"}
	older := crun(1, 3, cb("tde-parallel", "SUCCESS", "", b15))
	rerun := unfinished(crun(2, 10, cb("tde-parallel", "FAILURE", "", b15), cb("pgsm-parallel", "SUCCESS", "", b15)), "queued")
	end := day(10, 3)
	rerun.FinishedAt = &end
	rerun.Attempt = 2
	r := rowOf(t, compute([]Run{rerun, older}, nil, nil, nil), "15")
	if r.Status != "queued" {
		t.Errorf("status = %s", r.Status)
	}
	if r.LastRunAt == nil || !r.LastRunAt.Equal(day(10, 2)) || r.Failing != 1 || r.Total != 2 { // not 3 Nov
		t.Errorf("last = %v failing %d total %d", r.LastRunAt, r.Failing, r.Total)
	}
	if got, want := kinds(r.Runs), []string{"queued", "pass"}; !reflect.DeepEqual(got, want) {
		t.Errorf("kinds = %v", got)
	}
}

func TestComputeRunningMajorWithANewerQueuedRun(t *testing.T) {
	b19 := map[string]any{"VERSION": "ppg-19.0"}
	done := crun(1, 7, cb("tde-parallel", "SUCCESS", "", b19))
	running := unfinished(crun(2, 13, cb("pgsm-parallel", "SUCCESS", "", b19)), "in_progress")
	running.JobsStarted = true
	running.Jobs = []JobState{{Status: "completed", Conclusion: "failure"}, {Status: "in_progress"}}
	waiting := unfinished(crun(3, 13), "queued")
	waiting.StartedAt = time.Date(2026, 11, 14, 3, 5, 0, 0, time.UTC)
	d := compute([]Run{waiting, running, done}, nil, nil, nil)
	if r := rowOf(t, d, "19"); r.Status != "running" {
		t.Errorf("status = %s", r.Status)
	}
	if len(d.Active) != 2 || d.Active[0].Queued != true || len(d.Active[0].Majors) != 0 ||
		d.Active[1].Queued || !reflect.DeepEqual(d.Active[1].Majors, []string{"19"}) || d.Active[1].Done != 1 {
		t.Errorf("active = %+v", d.Active)
	}
}

func TestComputeRunReportedQueuedWhileItsJobsRunIsRunning(t *testing.T) {
	b := cb("tde-parallel", "SUCCESS", "", map[string]any{"VERSION": "ppg-19.0"})
	r := unfinished(crun(1, 16, b), "queued")
	r.JobsStarted = true
	start := time.Date(2026, 11, 16, 15, 5, 0, 0, time.UTC)
	r.JobsStartedAt = &start
	d := compute([]Run{r}, nil, nil, nil)
	if len(d.Active) != 1 || d.Active[0].Queued || !d.Active[0].Since.Equal(start) {
		t.Errorf("active = %+v", d.Active)
	}
	if rowOf(t, d, "19").Status != "running" {
		t.Errorf("status = %s", rowOf(t, d, "19").Status)
	}
}

func TestComputeRunWithNoStartedJobStaysQueued(t *testing.T) {
	b := cb("tde-parallel", "SUCCESS", "", map[string]any{"VERSION": "ppg-19.0"})
	r := unfinished(crun(1, 16, b), "queued")
	d := compute([]Run{r}, nil, nil, nil)
	if len(d.Active) != 1 || !d.Active[0].Queued || !d.Active[0].Since.Equal(r.AttemptStartedAt) {
		t.Errorf("active = %+v", d.Active)
	}
}

func TestComputeBuildsWithoutAResultAreNotRunNotFailing(t *testing.T) {
	b19 := map[string]any{"VERSION": "ppg-19.0"}
	var builds []Build
	for i := 0; i < 26; i++ {
		builds = append(builds, cb("pgsm-parallel", "SUCCESS", "", b19))
	}
	for i := 0; i < 13; i++ {
		builds = append(builds, cb("docker-server-parallel", "FAILURE", "POSTGIS="+itoa(int64(i%2)), b19))
	}
	for _, io := range []string{"worker", "sync", "io_uring", "worker", "sync", "io_uring"} {
		b := cb("ppg-multiOS-parallel", "", "IO_METHOD="+io, b19)
		b.BuildURL = ""
		b.Error = "boom"
		builds = append(builds, b)
	}
	d := compute([]Run{crun(1, 14, builds...)}, nil, nil, nil)
	r := rowOf(t, d, "19")
	if r.Failing != 13 || r.Total != 39 || r.NotRun != 6 {
		t.Errorf("failing %d total %d not_run %d", r.Failing, r.Total, r.NotRun)
	}
	if got := len(d.Details["19"].NotRun); got != 6 {
		t.Errorf("detail not_run = %d", got)
	}
	if got := len(d.Failures); got != 13 { // not-run builds aren't failures
		t.Errorf("failures = %d", got)
	}
}

func TestComputeNotRunBuildsLinkToTheirGitHubJob(t *testing.T) {
	b19 := map[string]any{"VERSION": "ppg-19.0"}
	exact := cb("a-parallel", "", "x", b19)
	exact.JobURL = "https://github/job/9"
	exact.Error = "skipped"
	loose := cb("b-parallel", "", "", b19)
	r := crun(1, 14, exact, loose, cb("c-parallel", "SUCCESS", "", b19))
	got := compute([]Run{r}, nil, nil, nil).Details["19"].NotRun
	want := []NotRunBuild{
		{Label: "x", Pipeline: "a-parallel", Error: "skipped", JobURL: "https://github/job/9"},
		{Label: "default", Pipeline: "b-parallel", JobURL: r.URL}, // the run when the report names no job
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("not_run = %+v", got)
	}
}

func TestComputeKnownFailureCanMatchOneComponent(t *testing.T) {
	repack := withURL(componentBuild("pg_repack", "FAILURE", "18", ""), "r")
	backrest := withURL(componentBuild("pgbackrest", "FAILURE", "18", ""), "b")
	marks := []store.QAKnownFailure{markOf(1, repack, "PG-2914", true)}
	d := compute([]Run{crun(1, 6, repack, backrest)}, marks, nil, nil)
	got := map[string]bool{}
	for _, f := range d.Failures {
		got[f.BuildTitle] = f.New
	}
	want := map[string]bool{
		"component-generic-parallel · pg_repack":  false,
		"component-generic-parallel · pgbackrest": true, // a real new failure stays new
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("failures = %v", got)
	}
	// the all-majors mark covers another major's pg_repack too
	r19 := withURL(componentBuild("pg_repack", "FAILURE", "19", ""), "r19")
	d = compute([]Run{crun(2, 7, r19)}, marks, nil, nil)
	if len(d.Failures) != 1 || d.Failures[0].New || d.Failures[0].Ticket != "PG-2914" {
		t.Errorf("pg 19 = %+v", d.Failures)
	}
}

// componentBuild is a component-generic-parallel build: every component has
// the label "default"; the report's package tells them apart.
func componentBuild(product, result, major, url string) Build {
	b := cb("component-generic-parallel", result, "", map[string]any{"PRODUCT": product, "VERSION": "ppg-" + major + ".7"})
	b.Package = "percona-" + product
	b.Project = "isv:percona:ppg:staging:" + major
	if url != "" {
		b.BuildURL = url
	}
	return b
}

func TestComputeFailingSinceStaysSeparatePerComponent(t *testing.T) {
	runs := []Run{
		crun(3, 6, componentBuild("credcheck", "FAILURE", "18", "c3"), componentBuild("pg_repack", "FAILURE", "18", "p3")),
		crun(2, 5, componentBuild("credcheck", "SUCCESS", "18", "c2"), componentBuild("pg_repack", "FAILURE", "18", "p2")),
		crun(1, 4, componentBuild("credcheck", "SUCCESS", "18", "c1"), componentBuild("pg_repack", "FAILURE", "18", "p1")),
	}
	type sr struct {
		since time.Time
		runs  int
	}
	got := map[string]sr{}
	for _, f := range compute(runs, nil, nil, nil).Failures {
		got[f.Title] = sr{*f.Since, f.SinceRuns}
	}
	want := map[string]sr{
		"component-generic-parallel · credcheck": {day(6, 2), 1},
		"component-generic-parallel · pg_repack": {day(4, 2), 3},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("since = %v", got)
	}
}

func TestComputeSlowestBuildUsuallyComparesTheSameComponent(t *testing.T) {
	var runs []Run
	info := map[string]BuildInfo{}
	for i, c := range []struct {
		day            int
		repackS, credS float64
	}{{6, 3600, 60}, {5, 1800, 60}, {4, 1800, 60}} {
		r := "https://j/repack/" + itoa(int64(c.day))
		cc := "https://j/credcheck/" + itoa(int64(c.day))
		runs = append(runs, crun(int64(i+1), c.day, componentBuild("pg_repack", "SUCCESS", "18", r), componentBuild("credcheck", "SUCCESS", "18", cc)))
		info[r] = BuildInfo{URL: r, DurationS: c.repackS}
		info[cc] = BuildInfo{URL: cc, DurationS: c.credS}
	}
	s := compute(runs, nil, info, nil).Details["18"].Slowest
	if s == nil || s.Name != "component-generic-parallel · pg_repack" || s.DurationS != 3600 || s.UsualS == nil || *s.UsualS != 1800 {
		t.Errorf("slowest = %+v", s)
	}
}

func TestComputeSkippedAndBrokenNightsAreShown(t *testing.T) {
	schedule := map[string]string{"fri": "18"} // 6 and 13 Nov 2026 are Fridays
	skipped := crun(3, 13)
	tested := crun(2, 6, cb("tde-parallel", "SUCCESS", "", nil))
	r := rowOf(t, compute([]Run{skipped, tested}, nil, nil, schedule), "18")
	if got, want := kinds(r.Runs), []string{"skipped", "pass"}; !reflect.DeepEqual(got, want) {
		t.Errorf("kinds = %v", got)
	}
	if r.LastRunAt == nil || !r.LastRunAt.Equal(day(6, 2)) || r.Status != "pass" {
		t.Errorf("last run = %v status %s", r.LastRunAt, r.Status)
	}
	if r.LatestNight == nil || r.LatestNight.Kind != "skipped" || r.LatestNight.URL != skipped.URL || !r.LatestNight.StartedAt.Equal(day(13, 2)) {
		t.Errorf("latest night = %+v", r.LatestNight)
	}
	skipped.Conclusion = "failure"
	r = rowOf(t, compute([]Run{skipped, tested}, nil, nil, schedule), "18")
	if r.LatestNight == nil || r.LatestNight.Kind != "error" {
		t.Errorf("latest night = %+v", r.LatestNight)
	}
	// a night the schedule doesn't know (no schedule read) is left out
	r = rowOf(t, compute([]Run{skipped, tested}, nil, nil, nil), "18")
	if got := kinds(r.Runs); !reflect.DeepEqual(got, []string{"pass"}) || r.LatestNight != nil {
		t.Errorf("kinds = %v latest %v", got, r.LatestNight)
	}
	// a manual run without builds is not a scheduled night
	skipped.Event = "workflow_dispatch"
	r = rowOf(t, compute([]Run{skipped, tested}, nil, nil, schedule), "18")
	if got := kinds(r.Runs); !reflect.DeepEqual(got, []string{"pass"}) {
		t.Errorf("manual kinds = %v", got)
	}
}

func TestComputeStagingAndDevelFailuresAreKeptApartAndShowTheirProject(t *testing.T) {
	in := func(stage, result, url string) Build {
		b := withURL(cb("ppg-multiOS-parallel", result, "", map[string]any{"VERSION": "ppg-19.0"}), url)
		b.Project = "isv:percona:ppg:" + stage + ":19"
		return b
	}
	runs := []Run{
		crun(2, 14, in("staging", "FAILURE", "s2"), in("devel", "FAILURE", "d2")),
		crun(1, 7, in("staging", "SUCCESS", "s1"), in("devel", "FAILURE", "d1")),
	}
	d := compute(runs, nil, nil, nil)
	type sr struct {
		since time.Time
		runs  int
	}
	got := map[string]sr{}
	for _, f := range d.Failures {
		got[f.Project] = sr{*f.Since, f.SinceRuns}
	}
	want := map[string]sr{"ppg:staging:19": {day(14, 2), 1}, "ppg:devel:19": {day(7, 2), 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("since = %v", got)
	}
	if p := d.Details["19"].Projects; !reflect.DeepEqual(p, []string{"ppg:staging:19", "ppg:devel:19"}) {
		t.Errorf("projects = %v", p)
	}
}

func TestComputeMajorsFromScheduleAndRuns(t *testing.T) {
	runs := []Run{
		crun(1, 5, cb("a", "SUCCESS", "", map[string]any{"VERSION": "ppg-16.1"})),
		crun(2, 5, cb("a", "SUCCESS", "", map[string]any{"VERSION": "ppg-19.0"})),
	}
	d := compute(runs, nil, nil, map[string]string{"tue": "14", "mon": "9", "sat": "19", "sun": "16"})
	var got []string
	for _, m := range d.Majors {
		got = append(got, m.Major)
	}
	// the union of both, numeric and descending ("9" sorts below "14")
	if want := []string{"19", "16", "14", "9"}; !reflect.DeepEqual(got, want) {
		t.Errorf("majors = %v, want %v", got, want)
	}
	if want := []ScheduleDay{{"mon", "9"}, {"tue", "14"}, {"sat", "19"}, {"sun", "16"}}; !reflect.DeepEqual(d.Schedule, want) {
		t.Errorf("schedule = %v", d.Schedule)
	}
}

func TestComputePassingMarks(t *testing.T) {
	m18 := map[string]any{"VERSION": "ppg-18.6"}
	m17 := map[string]any{"VERSION": "ppg-17.2"}
	tde18 := func(result, u string) Build { return withURL(cb("tde-parallel", result, "", m18), u) }
	tde17 := func(result, u string) Build { return withURL(cb("tde-parallel", result, "", m17), u) }
	other18 := cb("pgsm-parallel", "SUCCESS", "", m18)
	other17 := cb("pgsm-parallel", "SUCCESS", "", m17)

	thisMajor := markOf(1, tde18("FAILURE", "x"), "PG-1", false)
	allMajors := markOf(2, tde18("FAILURE", "x"), "PG-2", true)
	stillFailing := markOf(3, cb("failing-parallel", "FAILURE", "", m18), "PG-3", false)
	neverMatched := markOf(4, cb("gone-parallel", "FAILURE", "", m18), "PG-4", false)
	marks := []store.QAKnownFailure{thisMajor, allMajors, stillFailing, neverMatched}

	runs := []Run{
		// PG 18, newest first: pass, (build absent), pass, fail
		crun(8, 9, tde18("SUCCESS", "a8"), other18, cb("failing-parallel", "FAILURE", "", m18)),
		crun(7, 8, other18),
		crun(6, 7, tde18("SUCCESS", "a6"), other18),
		crun(5, 6, tde18("FAILURE", "a5"), other18),
		// PG 17: pass, pass, fail
		crun(4, 9, tde17("SUCCESS", "b4"), other17),
		crun(3, 8, tde17("SUCCESS", "b3"), other17),
		crun(2, 7, tde17("FAILURE", "b2"), other17),
	}
	d := compute(runs, marks, nil, nil)
	got := map[int64]PassingMark{}
	for _, p := range d.PassingMarks {
		got[p.MarkID] = p
	}
	if len(got) != 2 {
		t.Fatalf("passing marks = %+v", d.PassingMarks)
	}
	// this major: the absent run is skipped; passes counted back to the failure
	if p := got[1]; p.PassingRuns != 2 || p.Ticket != "PG-1" || p.AllMajors ||
		p.TicketURL != "https://perconadev.atlassian.net/browse/PG-1" || p.Title != "title PG-1" ||
		p.BuildTitle != Title(tde18("", "")) {
		t.Errorf("this-major = %+v", p)
	}
	// all majors: the smallest of PG 18 (2) and PG 17 (2)
	if p := got[2]; p.PassingRuns != 2 || !p.AllMajors {
		t.Errorf("all-majors = %+v", p)
	}
}

func TestComputePassingMarksAllMajorsTakesTheSmallestCount(t *testing.T) {
	m18 := map[string]any{"VERSION": "ppg-18.6"}
	m17 := map[string]any{"VERSION": "ppg-17.2"}
	b18 := func(r string) Build { return cb("tde-parallel", r, "", m18) }
	b17 := func(r string) Build { return cb("tde-parallel", r, "", m17) }
	mark := markOf(1, b18("FAILURE"), "PG-2", true)
	runs := []Run{
		crun(6, 9, b18("SUCCESS")), crun(5, 8, b18("SUCCESS")), crun(4, 7, b18("SUCCESS")),
		crun(3, 9, b17("SUCCESS")), crun(2, 8, b17("FAILURE")),
	}
	d := compute(runs, []store.QAKnownFailure{mark}, nil, nil)
	if len(d.PassingMarks) != 1 || d.PassingMarks[0].PassingRuns != 1 {
		t.Errorf("passing = %+v", d.PassingMarks)
	}
}

func TestComputeAllMajorsMarkCoversOtherMajor(t *testing.T) {
	b18 := cb("tde-parallel", "FAILURE", "", map[string]any{"VERSION": "ppg-18.6"})
	b18.Project = "isv:percona:ppg:staging:18"
	b19 := cb("tde-parallel", "FAILURE", "", map[string]any{"VERSION": "ppg-19.0"})
	b19.Project = "isv:percona:ppg:staging:19"
	mark := markOf(7, b18, "PG-9", true)
	d := compute([]Run{crun(2, 7, b19), crun(1, 6, b18)}, []store.QAKnownFailure{mark}, nil, nil)
	if r := rowOf(t, d, "19"); r.Status != "known" || r.New != 0 || r.Failing != 1 {
		t.Errorf("pg 19 = %+v", r)
	}
	if r := rowOf(t, d, "18"); r.Status != "known" {
		t.Errorf("pg 18 = %+v", r)
	}
	for _, f := range d.Failures {
		if f.MarkID != 7 || f.Ticket != "PG-9" || !f.AllMajors || f.New {
			t.Errorf("failure = %+v", f)
		}
	}
	// a this-major mark for the same build wins over the all-majors one
	own := markOf(8, b19, "PG-10", false)
	d = compute([]Run{crun(2, 7, b19)}, []store.QAKnownFailure{mark, own}, nil, nil)
	if f := d.Failures[0]; f.MarkID != 8 || f.AllMajors {
		t.Errorf("failure = %+v", f)
	}
}

func TestComputeFailuresNewFirstThenMajorDescending(t *testing.T) {
	f := func(v string) Build {
		return cb("tde-parallel", "FAILURE", "", map[string]any{"VERSION": "ppg-" + v + ".1"})
	}
	b17, b18, b19 := f("17"), f("18"), f("19")
	d := compute([]Run{crun(3, 7, b19), crun(2, 6, b18), crun(1, 5, b17)},
		[]store.QAKnownFailure{markOf(1, b18, "PG-1", false)}, nil, nil)
	var got []string
	for _, x := range d.Failures {
		got = append(got, x.Major)
		if x.New != (x.MarkID == 0) {
			t.Errorf("new flag %+v", x)
		}
	}
	if want := []string{"19", "17", "18"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestComputeDoesNotReadTheClock(t *testing.T) {
	d := compute(nil, nil, nil, nil)
	if !d.Enabled || !d.GeneratedAt.Equal(testNow) {
		t.Errorf("enabled %v generated %v", d.Enabled, d.GeneratedAt)
	}
}

func TestComputeEmptyInputHasNoNullSlices(t *testing.T) {
	d := Compute(Input{})
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"schedule", "warnings", "active", "majors", "failures", "details", "passing_marks"} {
		if v := string(top[k]); v == "null" || v == "" {
			t.Errorf("%s = %q", k, v)
		}
	}

	// and with one run of builds: the nested slices too
	b := cb("tde-parallel", "FAILURE", "", nil)
	d = compute([]Run{crun(1, 5, b), unfinished(crun(2, 6), "queued")}, nil, nil, map[string]string{"mon": "17"})
	raw, _ = json.Marshal(d)
	if strings.Contains(string(raw), "null") {
		// pointers (last_run_at, runtime_s, ...) may legitimately be null
		var walk func(path string, v any)
		walk = func(path string, v any) {
			switch x := v.(type) {
			case map[string]any:
				for k, e := range x {
					if e == nil {
						switch k {
						case "refreshed_at", "last_run_at", "last_run_end_at", "latest_night", "runtime_s", "median_s", "slowest", "since":
						default:
							t.Errorf("null at %s.%s", path, k)
						}
					}
					walk(path+"."+k, e)
				}
			case []any:
				for i, e := range x {
					walk(path+"["+itoa(int64(i))+"]", e)
				}
			}
		}
		var tree any
		_ = json.Unmarshal(raw, &tree)
		walk("$", tree)
	}
}

func TestComputeRefreshedAtIsCopiedAndPassingMarksHideTheMarker(t *testing.T) {
	at := day(9, 12)
	b := cb("tde-parallel", "SUCCESS", "", map[string]any{"VERSION": "ppg-15.19"})
	d := Compute(Input{Runs: []Run{crun(1, 3, b)}, Now: testNow, RefreshedAt: &at})
	if d.RefreshedAt == nil || !d.RefreshedAt.Equal(at) {
		t.Errorf("RefreshedAt = %v", d.RefreshedAt)
	}
	if d := Compute(Input{Now: testNow}); d.RefreshedAt != nil {
		t.Errorf("RefreshedAt = %v, want nil", d.RefreshedAt)
	}
	j, err := json.Marshal(PassingMark{})
	if err != nil || strings.Contains(string(j), "marked_by") {
		t.Errorf("passing mark json = %s", j)
	}
}

func TestComputeJustStartedScheduledNightBelongsToTheScheduleMajor(t *testing.T) {
	sched := map[string]string{"tue": "17"} // 10 Nov 2026 is a Tuesday
	for _, tc := range []struct{ status, row string }{{"queued", "queued"}, {"in_progress", "running"}} {
		d := compute([]Run{unfinished(crun(5, 10), tc.status)}, nil, nil, sched)
		if len(d.Active) != 1 || !reflect.DeepEqual(d.Active[0].Majors, []string{"17"}) {
			t.Errorf("%s: active = %+v", tc.status, d.Active)
		}
		if r := rowOf(t, d, "17"); r.Status != tc.row {
			t.Errorf("%s: row = %s", tc.status, r.Status)
		}
	}
}

func TestComputeJustStartedManualRunStaysUnattributed(t *testing.T) {
	r := unfinished(crun(5, 10), "in_progress")
	r.Event = "workflow_dispatch"
	d := compute([]Run{r}, nil, nil, map[string]string{"tue": "17"})
	if len(d.Active) != 1 || len(d.Active[0].Majors) != 0 {
		t.Errorf("active = %+v", d.Active)
	}
	if r := rowOf(t, d, "17"); r.Status != "none" {
		t.Errorf("row = %s", r.Status)
	}
}
