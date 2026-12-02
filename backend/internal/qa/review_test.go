package qa

import (
	"errors"
	"strings"
	"testing"

	"github.com/percona/obs-dashboard/internal/release"
	"github.com/percona/obs-dashboard/internal/store"
)

// The shapes below are those of real nightly reports: entries of one qa:
// block that share a pipeline, an empty combo label, and params that differ
// only in what the key does not read.

// ubi is a container-lane build of the shared tools project for one image
// flavour: the flavour is the qa entry's name.
func ubi(flavour, result, serverVersion string) Build {
	b := cb("docker-component-parallel", result, "default", map[string]any{
		"VERSION": nil, "SERVER_VERSION": serverVersion,
		"REPOSITORY": "isv:/percona:/ppg:/staging:/common:/tools:/containers/" + flavour,
	})
	delete(b.Params, "VERSION")
	b.Project = "isv:percona:ppg:staging:common:tools:containers"
	b.Package = "pgbackrest"
	b.Name = flavour
	b.BuildURL = "https://jenkins/job/docker-component-parallel/" + flavour + serverVersion + "/"
	return b
}

func failureNamed(t *testing.T, d Dashboard, major, name string) Failure {
	t.Helper()
	for _, f := range d.Failures {
		if f.Major == major && f.Key.Name == name {
			return f
		}
	}
	t.Fatalf("no failure %s/%s in %+v", major, name, d.Failures)
	return Failure{}
}

func TestSiblingEntriesHaveTheirOwnKeyTitleAndStreak(t *testing.T) {
	if KeyOf(ubi("ubi8", "FAILURE", "18.1")) == KeyOf(ubi("ubi9", "FAILURE", "18.1")) {
		t.Fatal("siblings share a key")
	}
	// Newest first. ubi9 comes first in every run and passed last night:
	// matching on the first build with "the same key" used to end ubi8's
	// streak there.
	runs := []Run{
		crun(3, 9, ubi("ubi9", "SUCCESS", "18.1"), ubi("ubi8", "FAILURE", "18.1"), ubi("ubi10", "FAILURE", "18.1")),
		crun(2, 8, ubi("ubi9", "SUCCESS", "18.1"), ubi("ubi8", "FAILURE", "18.1"), ubi("ubi10", "SUCCESS", "18.1")),
		crun(1, 7, ubi("ubi9", "SUCCESS", "18.1"), ubi("ubi8", "FAILURE", "18.1"), ubi("ubi10", "SUCCESS", "18.1")),
	}
	d := compute(runs, nil, nil, nil)
	if len(d.Failures) != 2 {
		t.Fatalf("failures = %+v", d.Failures)
	}
	f8, f10 := failureNamed(t, d, "18", "ubi8"), failureNamed(t, d, "18", "ubi10")
	if f8.SinceRuns != 3 || f10.SinceRuns != 1 {
		t.Errorf("since runs: ubi8 %d (want 3), ubi10 %d (want 1)", f8.SinceRuns, f10.SinceRuns)
	}
	if f8.BuildTitle == f10.BuildTitle || !strings.Contains(f8.BuildTitle, "ubi8") {
		t.Errorf("titles %q / %q do not tell the siblings apart", f8.BuildTitle, f10.BuildTitle)
	}

	// Marking ubi8 as known must leave the ubi10 failure new.
	d = compute(runs, []store.QAKnownFailure{markOf(1, ubi("ubi8", "FAILURE", "18.1"), "PG-1", false)}, nil, nil)
	if f := failureNamed(t, d, "18", "ubi8"); f.New || f.Ticket != "PG-1" {
		t.Errorf("ubi8 = %+v", f)
	}
	if f := failureNamed(t, d, "18", "ubi10"); !f.New {
		t.Errorf("the ubi8 mark hides the ubi10 failure: %+v", f)
	}
	if r := rowOf(t, d, "18"); r.New != 1 || r.Failing != 2 {
		t.Errorf("row = %+v", r)
	}
}

func TestThisMajorMarkOnSharedProjectStaysOnItsMajor(t *testing.T) {
	// The shared tools project serves every major: its name has none.
	b17, b18 := ubi("ubi9", "FAILURE", "17.5"), ubi("ubi9", "FAILURE", "18.1")
	if KeyOf(b17) != KeyOf(b18) {
		t.Fatal("fixture: the two majors should share a key")
	}
	runs := []Run{crun(2, 9, b18), crun(1, 8, b17)}
	d := compute(runs, []store.QAKnownFailure{markOf(1, b18, "PG-1", false)}, nil, nil)
	if f := failureNamed(t, d, "18", "ubi9"); f.New {
		t.Errorf("pg 18 = %+v", f)
	}
	if f := failureNamed(t, d, "17", "ubi9"); !f.New {
		t.Errorf("a this-major mark for 18 covers 17: %+v", f)
	}
	// An all-majors mark does cover both.
	d = compute(runs, []store.QAKnownFailure{markOf(1, b18, "PG-1", true)}, nil, nil)
	for _, f := range d.Failures {
		if f.New {
			t.Errorf("all-majors mark misses %+v", f)
		}
	}
}

func TestMarkStoresNameAndMajor(t *testing.T) {
	s, db := newTestService(t, &fakeGH{}, nil)
	req := goodMark()
	req.Key.Name = "ubi9"
	if err := s.Mark("a@x.com", req); err != nil {
		t.Fatal(err)
	}
	req.Major = "17" // same key on another major: a second mark, not a replacement
	if err := s.Mark("a@x.com", req); err != nil {
		t.Fatal(err)
	}
	req.AllMajors = true
	if err := s.Mark("a@x.com", req); err != nil {
		t.Fatal(err)
	}
	m, _ := store.QAKnownFailures(db)
	if len(m) != 3 || m[0].Name != "ubi9" || m[0].Major != "16" || m[1].Major != "17" || m[2].Major != "" || !m[2].AllMajors {
		t.Fatalf("marks = %+v", m)
	}
	var name, major string
	if err := db.QueryRow(`SELECT name, major FROM qa_audit ORDER BY id LIMIT 1`).Scan(&name, &major); err != nil || name != "ubi9" || major != "16" {
		t.Errorf("audit = %q %q, err %v", name, major, err)
	}
}

func TestCrossMajorUpgradeReadsOldMajorFromItsProject(t *testing.T) {
	b := cb("tde-upgrade-parallel", "FAILURE", "default", map[string]any{
		"VERSION": nil, "TO_VERSION": "ppg-18.1", "FROM_VERSION": "",
		"FROM_OBS_PROJECT": "isv:percona:ppg:staging:17", "UPGRADE_TYPE": "server_major",
	})
	delete(b.Params, "VERSION")
	b.Package, b.Name = "percona-pg_tde", "percona-pg_tde.pg_tde-upgrade-server-major"
	if got := OldMajorOf(b.Params); got != "17" {
		t.Fatalf("old major = %q", got)
	}
	if got := Title(b); got != "tde-upgrade-parallel · pg_tde · pg_tde-upgrade-server-major · 17 → 18" {
		t.Errorf("title = %q", got)
	}
	// FROM_VERSION still wins, and a project without a major gives none.
	if got := OldMajorOf(map[string]any{"FROM_VERSION": "ppg-16.4", "FROM_OBS_PROJECT": "isv:percona:ppg:staging:17"}); got != "16" {
		t.Errorf("old major = %q", got)
	}
	if got := OldMajorOf(map[string]any{"FROM_OBS_PROJECT": "isv:percona:ppg:staging:common"}); got != "" {
		t.Errorf("old major = %q", got)
	}
}

func TestTitleLeavesOutAnEntryNameThatAddsNothing(t *testing.T) {
	b := cb("component-generic-parallel", "FAILURE", "default", map[string]any{"PRODUCT": "pg_audit"})
	b.Package, b.Name = "percona-pgaudit", "percona-pgaudit.pg_audit"
	if got := Title(b); got != "component-generic-parallel · pgaudit" {
		t.Errorf("title = %q", got)
	}
}

func TestBuildsOfReadsTheEntryNameAndKeepsOnlyReadParams(t *testing.T) {
	files := map[string][]byte{"qa-report.json": []byte(`{
		"pipeline": "docker-server-parallel", "project": "isv:percona:ppg:staging:18:containers", "name": "ubi8",
		"combos": [
			{"label": "WITH_POSTGIS=true", "result": "FAILURE", "error": null,
			 "params": {"SERVER_VERSION": "18.1", "PLATFORMS": "a b", "WITH_POSTGIS": "true",
			            "EXPECTED_VERSIONS": "percona-postgresql18=18.1\n..."}},
			{"label": "", "name": "other", "result": "SUCCESS", "params": null}
		]}`)}
	got, err := buildsOf(files)
	if err != nil || len(got) != 2 {
		t.Fatalf("builds = %+v, err %v", got, err)
	}
	if got[0].Name != "ubi8" || got[1].Name != "other" {
		t.Errorf("names = %q %q", got[0].Name, got[1].Name)
	}
	if p := got[0].Params; len(p) != 2 || p["SERVER_VERSION"] != "18.1" || p["PLATFORMS"] != "a b" {
		t.Errorf("params = %v", p)
	}
	if got[1].Params == nil {
		t.Error("params is nil")
	}
	// every param a reader asks for is kept
	all := map[string]any{}
	for _, k := range keptParams {
		all[k] = "17.1"
	}
	if kept := trimParams(all); len(kept) != len(all) {
		t.Errorf("kept %v", kept)
	}
}

func TestDashboardIsCachedUntilSomethingChanges(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(1, 28, "FAILURE", "")
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if f := mustDashboard(t, s).Failures; len(f) != 1 || !f[0].New {
		t.Fatalf("failures = %+v", f)
	}
	// Written behind the service's back: the cached dashboard does not see it.
	if _, err := db.Exec(`DELETE FROM qa_runs`); err != nil {
		t.Fatal(err)
	}
	if f := mustDashboard(t, s).Failures; len(f) != 1 {
		t.Fatalf("not served from the cache: %+v", f)
	}
	// A mark, a clear and a refresh each drop it.
	if _, err := db.Exec(`DELETE FROM qa_known_failures`); err != nil {
		t.Fatal(err)
	}
	mustRefresh(t, s)
	f := mustDashboard(t, s).Failures[0]
	if err := s.Mark("a@x.com", MarkRequest{Key: f.Key, Major: f.Major, Ticket: "PG-1"}); err != nil {
		t.Fatal(err)
	}
	f = mustDashboard(t, s).Failures[0]
	if f.New || f.Ticket != "PG-1" {
		t.Fatalf("after mark: %+v", f)
	}
	if err := s.Clear("a@x.com", f.MarkID); err != nil {
		t.Fatal(err)
	}
	if f := mustDashboard(t, s).Failures[0]; !f.New {
		t.Fatalf("after clear: %+v", f)
	}
}

func TestWarningsDoNotCarryErrorText(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(1, 28, "FAILURE", "")
	gh.errs["File"] = errors.New("dial tcp 10.0.0.7:443: connect: connection refused")
	gh.errs["Artifacts"] = errors.New("GET /repos/percona/obs-packaging/actions/runs/1/artifacts: 502")
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	w := mustDashboard(t, s).Warnings
	if len(w) != 2 {
		t.Fatalf("warnings = %v", w)
	}
	for _, x := range w {
		if strings.Contains(x, "10.0.0.7") || strings.Contains(x, "/repos/") {
			t.Errorf("warning carries the error: %q", x)
		}
	}
}

func TestFailureFromReportWithoutEntryNamesCannotBeMarked(t *testing.T) {
	// A report written before entry names: no "name" at all. An unnamed entry
	// in a newer report has "name": "" and stays markable.
	old, err := buildsOf(map[string][]byte{"qa-report.json": []byte(
		`{"pipeline": "p", "project": "ppg:staging:18", "combos": [{"label": "", "result": "FAILURE", "params": {"VERSION": "18.0"}}]}`)})
	if err != nil || len(old) != 1 || !old[0].NoName {
		t.Fatalf("old report: %+v, err %v", old, err)
	}
	for _, body := range []string{
		`{"pipeline": "p", "project": "x", "name": "", "combos": [{"label": "", "result": "FAILURE", "params": {}}]}`,
		`{"pipeline": "p", "project": "x", "combos": [{"label": "", "name": "ubi9", "result": "FAILURE", "params": {}}]}`,
	} {
		if b, _ := buildsOf(map[string][]byte{"r.json": []byte(body)}); len(b) != 1 || b[0].NoName {
			t.Errorf("%s: %+v", body, b)
		}
	}

	gh := newFakeGH()
	gh.runs = append(gh.runs, ghRun(1, "completed", "success", "schedule", 28))
	gh.addArtifact(1, 10, "qa-report-0", day(28, 3), map[string][]byte{"qa-report.json": []byte(
		`{"pipeline": "p", "project": "ppg:staging:18", "combos": [{"label": "", "result": "FAILURE", "params": {"VERSION": "18.0"}}]}`)})
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	f := mustDashboard(t, s).Failures
	if len(f) != 1 || f[0].Markable {
		t.Fatalf("failures = %+v", f)
	}
	err = s.Mark("a@x.com", MarkRequest{Key: f[0].Key, Major: f[0].Major, Ticket: "PG-1"})
	if !errors.Is(err, ErrBadMark) || markCount(t, db) != 0 {
		t.Fatalf("err = %v, marks = %d", err, markCount(t, db))
	}
}

func TestMarksThatMatchNoBuildAreListedAsUnseen(t *testing.T) {
	now := ubi("ubi9", "FAILURE", "18.1")
	renamed := ubi("ubi9-old", "FAILURE", "18.1") // the entry's name before a rename
	notRun := ubi("ubi10", "FAILURE", "18.1")
	notRun.Result = nil
	marks := []store.QAKnownFailure{
		markOf(1, now, "PG-1", false),
		markOf(2, renamed, "PG-2", false),
		markOf(3, notRun, "PG-3", false), // matched, though the build did not run
	}
	d := compute([]Run{crun(1, 9, now, notRun)}, marks, nil, nil)
	if len(d.UnseenMarks) != 1 || d.UnseenMarks[0].MarkID != 2 || d.UnseenMarks[0].Ticket != "PG-2" ||
		d.UnseenMarks[0].BuildTitle != "docker-component-parallel · pgbackrest · ubi9-old" {
		t.Fatalf("unseen = %+v", d.UnseenMarks)
	}
	if len(d.PassingMarks) != 0 {
		t.Errorf("passing = %+v", d.PassingMarks)
	}
}

func TestJobWithoutReportShowsAsNotRunAndKeepsItsMarks(t *testing.T) {
	// Night 1: both QA jobs report. Night 2: the ubi8 job dies (runner lost),
	// so only ubi9 reports, and passes.
	report := func(flavour, result string) map[string][]byte {
		return reportFiles("OBS QA / ppg:staging:18:containers / "+flavour, "docker-server-parallel", "isv:percona:ppg:staging:18:containers",
			map[string]any{"label": "", "name": flavour, "result": result, "params": map[string]any{"SERVER_VERSION": "18.1"}})
	}
	gh := newFakeGH()
	gh.runs = append(gh.runs, ghRun(2, "completed", "failure", "schedule", 28), ghRun(1, "completed", "failure", "schedule", 21))
	gh.addArtifact(1, 10, "qa-report-0", day(21, 3), report("ubi8", "FAILURE"))
	gh.addArtifact(1, 11, "qa-report-1", day(21, 3), report("ubi9", "SUCCESS"))
	gh.addArtifact(2, 21, "qa-report-1", day(28, 3), report("ubi9", "SUCCESS"))
	for id := int64(1); id <= 2; id++ {
		gh.jobs[id] = []release.Job{
			{ID: id*100 + 1, Name: "OBS QA / ppg:staging:18:containers / ubi8", Status: "completed", Conclusion: "failure", HTMLURL: "https://github/job/ubi8"},
			{ID: id*100 + 2, Name: "OBS QA / ppg:staging:18:containers / ubi9", Status: "completed", Conclusion: "success", HTMLURL: "https://github/job/ubi9"},
			{ID: id*100 + 3, Name: "OBS QA / ppg:staging:18:containers / ubi10", Status: "completed", Conclusion: "skipped"},
			{ID: id*100 + 4, Name: "Aggregate QA badges", Status: "completed", Conclusion: "failure"},
		}
	}
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	d := mustDashboard(t, s)
	// Night 1's failure was marked; on night 2 that build is simply absent.
	k := Key{Pipeline: "docker-server-parallel", Project: "ppg:staging:18:containers", Name: "ubi8", Label: "default"}
	if err := s.Mark("a@x.com", MarkRequest{Key: k, Major: "18", Ticket: "PG-1"}); err != nil {
		t.Fatal(err)
	}
	d = mustDashboard(t, s)
	r := rowOf(t, d, "18")
	if r.Total != 1 || r.NotRun != 1 || r.Failing != 0 {
		t.Fatalf("row = %+v", r)
	}
	nr := d.Details["18"].NotRun
	if len(nr) != 1 || nr[0].Pipeline != "ppg:staging:18:containers / ubi8" || nr[0].Label != "" ||
		nr[0].JobURL != "https://github/job/ubi8" || nr[0].Error != NoReportError {
		t.Fatalf("not run = %+v", nr)
	}
	if len(d.UnseenMarks) != 0 || len(d.PassingMarks) != 0 {
		t.Fatalf("a mark on a job without a report is listed: unseen %+v passing %+v", d.UnseenMarks, d.PassingMarks)
	}
}

func TestNoReportJobs(t *testing.T) {
	jobs := []release.Job{{Name: "OBS QA / ppg:staging:common:tools / x", Status: "completed", Conclusion: "failure", HTMLURL: "u"}}
	// A report written by an older workflow names no job: nothing to match.
	old := []Build{{Pipeline: "p"}}
	if got := addNoReportJobs(old, jobs); len(got) != 1 {
		t.Errorf("old workflow: %+v", got)
	}
	// An artifact with the job's name only: the job died before its report.
	got, err := buildsOf(map[string][]byte{"qa-job.txt": []byte("OBS QA / ppg:staging:17 / pg_repack\n")})
	if err != nil || len(got) != 1 || !got[0].NoReport || !got[0].NotRun() || MajorOf(got[0].Params, got[0].Label) != "17" {
		t.Fatalf("job-only artifact: %+v, err %v", got, err)
	}
	// A job of a project that names no major goes to the run's major.
	orphan := addNoReportJobs(nil, jobs)
	if len(orphan) != 1 || MajorOf(orphan[0].Params, orphan[0].Label) != "" {
		t.Fatalf("orphan = %+v", orphan)
	}
	d := compute([]Run{crun(1, 9, cb("p", "SUCCESS", "", nil), orphan[0])}, nil, nil, nil)
	if r := rowOf(t, d, "18"); r.NotRun != 1 || r.Total != 1 {
		t.Errorf("row = %+v", r)
	}
}
