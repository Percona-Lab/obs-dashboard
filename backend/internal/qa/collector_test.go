package qa

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/percona/obs-dashboard/internal/release"
	"github.com/percona/obs-dashboard/internal/store"
)

var collectNow = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func newTestService(t *testing.T, gh *fakeGH, j *Jenkins) (*Service, *sql.DB) {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return NewService(Options{
		GitHub: gh, Jenkins: j, DB: db, TicketURL: "https://jira/{ticket}",
		Now: func() time.Time { return collectNow },
	}), db
}

func mustRefresh(t *testing.T, s *Service) {
	t.Helper()
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func mustDashboard(t *testing.T, s *Service) Dashboard {
	t.Helper()
	d, err := s.Dashboard()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// ghRun is a run of the nightly that started on the day at 02:00.
func ghRun(id int64, status, conclusion, event string, d int) release.Run {
	start := day(d, 2)
	return release.Run{
		ID: id, Attempt: 1, Status: status, Conclusion: conclusion, Event: event,
		HTMLURL:   "https://github/run/" + itoa(id),
		CreatedAt: start, StartedAt: start, UpdatedAt: start.Add(time.Hour),
	}
}

// addNight adds a finished nightly with one report of one build of major 18.
func (f *fakeGH) addNight(id int64, d int, result any, buildURL string) {
	f.runs = append(f.runs, ghRun(id, "completed", "success", "schedule", d))
	f.addArtifact(id, id*10, "qa-report-0", day(d, 3),
		reportFiles("OBS QA / pg / a", "ppg-pipeline", "ppg:staging:18", combo("default", result, "18", buildURL)))
}

func storedBuilds(t *testing.T, db *sql.DB, id int64) []Build {
	t.Helper()
	runs, err := store.QARuns(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		if r.ID == id {
			var b []Build
			if err := json.Unmarshal(r.Builds, &b); err != nil {
				t.Fatal(err)
			}
			return b
		}
	}
	t.Fatalf("run %d is not stored", id)
	return nil
}

func storedIDs(t *testing.T, db *sql.DB) []int64 {
	t.Helper()
	runs, err := store.QARuns(db)
	if err != nil {
		t.Fatal(err)
	}
	ids := []int64{}
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestRefreshStoresFinishedRunOnce(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(1, 28, "SUCCESS", "")
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	mustRefresh(t, s)
	if n := gh.count("Artifacts:1"); n != 1 {
		t.Fatalf("Artifacts called %d times, want 1", n)
	}
	if n := gh.count("ArtifactFiles:10"); n != 1 {
		t.Fatalf("ArtifactFiles called %d times, want 1", n)
	}
	if b := storedBuilds(t, db, 1); len(b) != 1 || b[0].Job != "OBS QA / pg / a" || b[0].Label != "default" {
		t.Fatalf("builds = %+v", b)
	}
	d := mustDashboard(t, s)
	if r := rowOf(t, d, "18"); r.Status != "pass" || r.Total != 1 {
		t.Fatalf("row = %+v", r)
	}
	if len(d.Warnings) != 0 {
		t.Fatalf("warnings = %v", d.Warnings)
	}
}

func TestRefreshNewestArtifactPerNameWins(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(3, "completed", "success", "schedule", 28)}
	files := func(result string) map[string][]byte {
		return reportFiles("OBS QA / pg / a", "p", "ppg:staging:18", combo("default", result, "18", ""))
	}
	gh.addArtifact(3, 31, "qa-report-3", day(28, 3), files("FAILURE"))
	gh.addArtifact(3, 32, "qa-report-3", day(28, 5), files("SUCCESS"))
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if r := rowOf(t, mustDashboard(t, s), "18"); r.Status != "pass" || r.Total != 1 || r.Failing != 0 {
		t.Fatalf("row = %+v", r)
	}
	if gh.count("ArtifactFiles:31") != 0 {
		t.Fatal("the older artifact was downloaded")
	}
}

func TestRefreshIgnoresExpiredArtifacts(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(4, "completed", "success", "schedule", 28)}
	gh.addArtifact(4, 41, "qa-report-1", day(28, 3),
		reportFiles("j", "p", "ppg:staging:18", combo("default", "FAILURE", "18", "")))
	gh.addArtifact(4, 42, "qa-report-2", day(28, 3),
		reportFiles("j", "p", "ppg:staging:18", combo("default", "SUCCESS", "18", "")))
	gh.artifacts[4][0].Expired = true
	gh.addArtifact(4, 43, "other-3", day(28, 3), reportFiles("j", "p", "ppg:staging:18", combo("x", "FAILURE", "18", "")))
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if b := storedBuilds(t, db, 4); len(b) != 1 || *b[0].Result != "SUCCESS" {
		t.Fatalf("builds = %+v", b)
	}
	if gh.count("ArtifactFiles:41") != 0 || gh.count("ArtifactFiles:43") != 0 {
		t.Fatal("an expired or foreign artifact was downloaded")
	}
}

func qaJob(id int64, name, status, conclusion string) release.Job {
	return release.Job{ID: id, Name: name, Status: status, Conclusion: conclusion, HTMLURL: "https://github/job/" + itoa(id)}
}

func TestRefreshUnfinishedRunProgress(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(5, "in_progress", "", "schedule", 29)}
	gh.jobs[5] = []release.Job{
		qaJob(51, "OBS QA / a", "completed", "failure"),
		qaJob(52, "OBS QA / b", "in_progress", ""),
		qaJob(53, "OBS QA / c", "queued", ""),
		qaJob(54, "build", "completed", "success"),
	}
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	d := mustDashboard(t, s)
	if len(d.Active) != 1 {
		t.Fatalf("active = %+v", d.Active)
	}
	a := d.Active[0]
	if a.Done != 1 || a.Total != 3 || a.Failing != 1 || a.Queued || len(a.Jobs) != 3 {
		t.Fatalf("active = %+v", a)
	}
	if len(storedIDs(t, db)) != 0 {
		t.Fatal("an unfinished run was stored")
	}
}

func TestRefreshQueuedUntilAJobStarts(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(6, "queued", "", "schedule", 29)}
	gh.jobs[6] = []release.Job{qaJob(61, "OBS QA / a", "queued", "")}
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if a := mustDashboard(t, s).Active; len(a) != 1 || !a[0].Queued {
		t.Fatalf("active = %+v", a)
	}
	gh.jobs[6] = []release.Job{qaJob(61, "OBS QA / a", "in_progress", "")}
	mustRefresh(t, s)
	if a := mustDashboard(t, s).Active; len(a) != 1 || a[0].Queued {
		t.Fatalf("active = %+v", a)
	}
}

func TestRefreshUnfinishedReportsDownloadedOnce(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(7, "in_progress", "", "schedule", 29)}
	for _, id := range []int64{71, 72} {
		gh.addArtifact(7, id, "qa-report-"+itoa(id), day(29, 3),
			reportFiles("j", "p", "ppg:staging:18", combo("default", "SUCCESS", "18", "")))
	}
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	mustRefresh(t, s)
	mustRefresh(t, s)
	for _, id := range []string{"ArtifactFiles:71", "ArtifactFiles:72"} {
		if n := gh.count(id); n != 1 {
			t.Fatalf("%s called %d times, want 1", id, n)
		}
	}
}

func TestRefreshRunningJobJenkinsLink(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(8, "in_progress", "", "schedule", 29)}
	gh.jobs[8] = []release.Job{
		qaJob(81, "OBS QA / a", "in_progress", ""),
		qaJob(82, "OBS QA / b", "in_progress", ""),
	}
	note := func(u string) []release.Annotation {
		return []release.Annotation{{Level: "notice", Title: release.AnnotationJenkins, Message: "ppg:staging:18 " + u}}
	}
	gh.annotations[81] = note("https://jenkins.example.com/job/x/5/")
	gh.annotations[82] = note("https://evil.example.org/job/x/5/")
	s, _ := newTestService(t, gh, &Jenkins{BaseURL: "https://jenkins.example.com/", User: "u", Token: "t"})
	mustRefresh(t, s)
	jobs := mustDashboard(t, s).Active[0].Jobs
	if jobs[0].JenkinsURL != "https://jenkins.example.com/job/x/5/" || jobs[1].JenkinsURL != "" {
		t.Fatalf("jobs = %+v", jobs)
	}
	mustRefresh(t, s)
	if n := gh.count("Annotations:81"); n != 1 {
		t.Fatalf("a link once found was asked for again: %d calls", n)
	}
}

func TestRefreshRunningJobJenkinsLinkWithoutJenkins(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(8, "in_progress", "", "schedule", 29)}
	gh.jobs[8] = []release.Job{qaJob(81, "OBS QA / a", "in_progress", ""), qaJob(82, "OBS QA / b", "in_progress", "")}
	gh.annotations[81] = []release.Annotation{{Title: release.AnnotationJenkins, Message: "p https://j.example.com/job/1/"}}
	gh.annotations[82] = []release.Annotation{{Title: release.AnnotationJenkins, Message: "p javascript:alert(1)"}}
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	jobs := mustDashboard(t, s).Active[0].Jobs
	if jobs[0].JenkinsURL != "https://j.example.com/job/1/" || jobs[1].JenkinsURL != "" {
		t.Fatalf("jobs = %+v", jobs)
	}
}

func TestRefreshBadArtifactSkipsRun(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(777, 28, "FAILURE", "")
	gh.addNight(888, 27, "SUCCESS", "")
	gh.files[7770] = map[string][]byte{"qa-report.json": []byte("{not json")}
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if ids := storedIDs(t, db); len(ids) != 1 || ids[0] != 888 {
		t.Fatalf("stored = %v", ids)
	}
	warned := false
	for _, w := range mustDashboard(t, s).Warnings {
		warned = warned || strings.Contains(w, "777")
	}
	if !warned {
		t.Fatalf("no warning names run 777: %v", mustDashboard(t, s).Warnings)
	}
	// Fixed on GitHub: the next refresh stores it.
	gh.files[7770] = reportFiles("j", "p", "ppg:staging:18", combo("default", "FAILURE", "18", ""))
	mustRefresh(t, s)
	if len(storedIDs(t, db)) != 2 {
		t.Fatalf("stored = %v", storedIDs(t, db))
	}
}

func TestRefreshGitHubFailureKeepsData(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(1, 28, "FAILURE", "")
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	gh.errs["WorkflowRuns"] = errors.New("boom")
	if err := s.Refresh(context.Background()); err == nil {
		t.Fatal("no error")
	}
	d := mustDashboard(t, s)
	if r := rowOf(t, d, "18"); r.Status != "fail" {
		t.Fatalf("row = %+v", r)
	}
	if len(d.Warnings) != 1 || !strings.Contains(d.Warnings[0], "Last refresh failed") || !strings.Contains(d.Warnings[0], "boom") ||
		!strings.Contains(d.Warnings[0], "Showing data from") {
		t.Fatalf("warnings = %v", d.Warnings)
	}
	delete(gh.errs, "WorkflowRuns")
	mustRefresh(t, s)
	if w := mustDashboard(t, s).Warnings; len(w) != 0 {
		t.Fatalf("warnings = %v", w)
	}
}

func TestRefreshRerunReplacesStoredRun(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(9, 28, "FAILURE", "")
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	first := ghRun(9, "completed", "success", "schedule", 28)

	// Attempt 2 is running: the stored failure still shows.
	re := ghRun(9, "in_progress", "", "schedule", 28)
	re.Attempt = 2
	re.StartedAt = day(28, 8)
	re.UpdatedAt = day(28, 8)
	gh.runs = []release.Run{re}
	gh.attempts["9/1"] = first
	gh.jobs[9] = []release.Job{qaJob(91, "OBS QA / a", "in_progress", "")}
	gh.attemptJobs["9/2"] = gh.jobs[9]
	mustRefresh(t, s)
	d := mustDashboard(t, s)
	if len(d.Active) != 1 || !d.Active[0].Rerun || len(d.Failures) != 1 {
		t.Fatalf("active = %+v failures = %+v", d.Active, d.Failures)
	}
	if b := storedBuilds(t, db, 9); len(b) != 1 || *b[0].Result != "FAILURE" {
		t.Fatalf("the unfinished re-run changed the stored run: %+v", b)
	}

	// Attempt 2 finished with a newer, passing report.
	re.Status, re.Conclusion, re.UpdatedAt = "completed", "success", day(28, 9)
	gh.runs = []release.Run{re}
	gh.addArtifact(9, 92, "qa-report-0", day(28, 9),
		reportFiles("OBS QA / pg / a", "ppg-pipeline", "ppg:staging:18", combo("default", "SUCCESS", "18", "")))
	mustRefresh(t, s)
	if r := rowOf(t, mustDashboard(t, s), "18"); r.Status != "pass" {
		t.Fatalf("row = %+v", r)
	}
	runs, _ := store.QARuns(db)
	if len(runs) != 1 || runs[0].Attempt != 2 || !runs[0].StartedAt.Equal(first.StartedAt) ||
		!runs[0].FinishedAt.Equal(first.UpdatedAt) {
		t.Fatalf("stored = %+v", runs)
	}
}

func TestRefreshNotRunBuildGetsJobURL(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(10, "completed", "success", "schedule", 28)}
	gh.addArtifact(10, 100, "qa-report-0", day(28, 3),
		reportFiles("OBS QA / p / x", "p", "ppg:staging:18", combo("default", nil, "18", "")))
	gh.jobs[10] = []release.Job{qaJob(101, "OBS QA / p / x", "completed", "success")}
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	b := storedBuilds(t, db, 10)
	if len(b) != 1 || !b[0].NotRun() || b[0].JobURL != "https://github/job/101" {
		t.Fatalf("builds = %+v", b)
	}
}

func TestRefreshErrorIsShortened(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(11, "completed", "success", "schedule", 28)}
	c := combo("", "FAILURE", "18", "")
	c["error"] = "Jenkins said no: <html>" + strings.Repeat("x", 500)
	c["package"] = "percona-pgaudit"
	gh.addArtifact(11, 110, "qa-report-0", day(28, 3), reportFiles("j", "p", "ppg:staging:18", c))
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	b := storedBuilds(t, db, 11)
	if b[0].Error != "Jenkins said no" || b[0].Package != "percona-pgaudit" || b[0].Label != "default" {
		t.Fatalf("build = %+v", b[0])
	}
}

func TestRefreshScheduledRunWithoutBuildsIsStored(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(12, "completed", "success", "schedule", 28)}
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if ids := storedIDs(t, db); len(ids) != 1 || ids[0] != 12 {
		t.Fatalf("stored = %v", ids)
	}
}

func TestRefreshManualRunWithoutBuildsIsDropped(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(13, "completed", "success", "workflow_dispatch", 28)}
	s, db := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if ids := storedIDs(t, db); len(ids) != 0 {
		t.Fatalf("stored = %v", ids)
	}
}

// jenkinsFixture serves a successful build for every path and counts the
// builds asked for.
type jenkinsFixture struct {
	mu   sync.Mutex
	hits map[string]int
	code int
}

func newJenkinsFixture(t *testing.T, code int) (*jenkinsFixture, *Jenkins) {
	t.Helper()
	f := &jenkinsFixture{hits: map[string]int{}, code: code}
	_, j := jenkinsServer(t, func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.hits[r.URL.Path]++
		f.mu.Unlock()
		if f.code != http.StatusOK {
			w.WriteHeader(f.code)
			return
		}
		w.Write([]byte(`{"building":false,"duration":90000,"result":"SUCCESS"}`))
	})
	return f, j
}

func TestRefreshJenkinsOnlyForShownRuns(t *testing.T) {
	f, j := newJenkinsFixture(t, http.StatusOK)
	gh := newFakeGH()
	for i := 1; i <= 7; i++ {
		gh.addNight(int64(i), 20+i, "SUCCESS", j.BaseURL+"job/x/"+itoa(int64(i))+"/")
	}
	s, db := newTestService(t, gh, j)
	mustRefresh(t, s)
	if len(f.hits) != RunsShown {
		t.Fatalf("hits = %v", f.hits)
	}
	for i := 3; i <= 7; i++ {
		if f.hits["/job/x/"+itoa(int64(i))+"/api/json"] != 1 {
			t.Fatalf("run %d: hits = %v", i, f.hits)
		}
	}
	mustRefresh(t, s)
	for _, n := range f.hits {
		if n != 1 {
			t.Fatalf("a stored build was asked for again: %v", f.hits)
		}
	}
	if m, _ := store.QAJenkinsBuilds(db); len(m) != RunsShown {
		t.Fatalf("stored builds = %v", m)
	}
	if rowOf(t, mustDashboard(t, s), "18").RuntimeS == nil {
		t.Fatal("dashboard does not use the stored Jenkins builds")
	}
}

func TestRefreshJenkinsForeignBuildURLIsSilent(t *testing.T) {
	_, j := newJenkinsFixture(t, http.StatusOK)
	gh := newFakeGH()
	gh.addNight(1, 28, "SUCCESS", "https://evil.example.org/job/x/1/")
	s, db := newTestService(t, gh, j)
	mustRefresh(t, s)
	if m, _ := store.QAJenkinsBuilds(db); len(m) != 0 {
		t.Fatalf("stored builds = %v", m)
	}
	if w := mustDashboard(t, s).Warnings; len(w) != 0 {
		t.Fatalf("warnings = %v", w)
	}
}

func TestRefreshJenkinsUnavailableAddsWarning(t *testing.T) {
	_, j := newJenkinsFixture(t, http.StatusUnauthorized)
	gh := newFakeGH()
	for i := 1; i <= 3; i++ {
		gh.addNight(int64(i), 20+i, "SUCCESS", j.BaseURL+"job/x/"+itoa(int64(i))+"/")
	}
	s, db := newTestService(t, gh, j)
	mustRefresh(t, s)
	d := mustDashboard(t, s)
	if len(d.Warnings) != 1 || !strings.Contains(d.Warnings[0], "Jenkins") {
		t.Fatalf("warnings = %v", d.Warnings)
	}
	if m, _ := store.QAJenkinsBuilds(db); len(m) != 0 {
		t.Fatalf("stored builds = %v", m)
	}
	if len(storedIDs(t, db)) != 3 {
		t.Fatal("GitHub data was not kept")
	}
}

func TestRefreshScheduleUnreadableKeepsLastCopy(t *testing.T) {
	gh := newFakeGH()
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	before := mustDashboard(t, s)
	if len(before.Schedule) != 2 || len(before.Warnings) != 0 {
		t.Fatalf("schedule = %+v warnings = %v", before.Schedule, before.Warnings)
	}
	gh.errs["File"] = errors.New("nope")
	mustRefresh(t, s)
	after := mustDashboard(t, s)
	if len(after.Schedule) != 2 || len(after.Warnings) != 1 || !strings.Contains(after.Warnings[0], SchedulePath) {
		t.Fatalf("schedule = %+v warnings = %v", after.Schedule, after.Warnings)
	}
	gh.errs = map[string]error{}
	gh.repoFiles[SchedulePath] = []byte("mon: [1\n")
	mustRefresh(t, s)
	if after := mustDashboard(t, s); len(after.Schedule) != 2 || len(after.Warnings) != 1 {
		t.Fatalf("schedule = %+v warnings = %v", after.Schedule, after.Warnings)
	}
}

func TestRefreshRetention(t *testing.T) {
	gh := newFakeGH()
	s, db := newTestService(t, gh, nil)
	put := func(id int64, started time.Time, buildURL string) {
		raw, _ := json.Marshal([]Build{{Pipeline: "p", Project: "ppg:staging:18", Label: "default", BuildURL: buildURL}})
		err := store.UpsertQARun(db, store.QARun{ID: id, Attempt: 1, Event: "schedule", Conclusion: "success",
			StartedAt: started, FinishedAt: started.Add(time.Hour), Builds: raw})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.UpsertQAJenkinsBuild(db, store.QAJenkinsBuild{URL: buildURL, DurationS: 1}); err != nil {
			t.Fatal(err)
		}
	}
	put(1, collectNow.Add(-91*24*time.Hour), "https://j/old/")
	put(2, collectNow.Add(-24*time.Hour), "https://j/new/")
	mustRefresh(t, s)
	if ids := storedIDs(t, db); len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("stored = %v", ids)
	}
	m, _ := store.QAJenkinsBuilds(db)
	if _, ok := m["https://j/new/"]; !ok || len(m) != 1 {
		t.Fatalf("jenkins rows = %v", m)
	}
}

func TestServiceNextWait(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(1, "in_progress", "", "schedule", 29)}
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	if w := s.nextWait(); w != RefreshActive {
		t.Fatalf("wait = %v", w)
	}
	gh.runs = []release.Run{ghRun(1, "completed", "success", "schedule", 29)}
	mustRefresh(t, s)
	if w := s.nextWait(); w != RefreshIdle {
		t.Fatalf("wait = %v", w)
	}
}

func TestServiceRunStopsOnCancel(t *testing.T) {
	s, _ := newTestService(t, newFakeGH(), nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestParseSchedule(t *testing.T) {
	got, err := ParseSchedule([]byte("mon: 18\ntue: \"17\"\nwed:\nfoo: 9\nsun: 16\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got["mon"] != "18" || got["tue"] != "17" || got["sun"] != "16" {
		t.Fatalf("got = %v", got)
	}
	if _, err := ParseSchedule([]byte("mon: [1")); err == nil {
		t.Fatal("no error for invalid YAML")
	}
}

func TestRefreshTransientErrorKeepsUnfinishedRun(t *testing.T) {
	gh := newFakeGH()
	gh.runs = []release.Run{ghRun(20, "in_progress", "", "schedule", 29)}
	gh.jobs[20] = []release.Job{qaJob(201, "OBS QA / a", "in_progress", "")}
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	gh.errs["Jobs"] = errors.New("502")
	mustRefresh(t, s)
	d := mustDashboard(t, s)
	if len(d.Active) != 1 || d.Active[0].Total != 1 {
		t.Fatalf("active = %+v", d.Active)
	}
	if w := s.nextWait(); w != RefreshActive {
		t.Fatalf("wait = %v", w)
	}
	warned := false
	for _, w := range d.Warnings {
		warned = warned || strings.Contains(w, "20")
	}
	if !warned {
		t.Fatalf("warnings = %v", d.Warnings)
	}
}

func TestDashboardRefreshedAtIsTheLastSuccessfulRefresh(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(1, 28, "FAILURE", "")
	s, _ := newTestService(t, gh, nil)
	if d := mustDashboard(t, s); d.RefreshedAt != nil {
		t.Fatalf("before any refresh: %v", d.RefreshedAt)
	}
	mustRefresh(t, s)
	if d := mustDashboard(t, s); d.RefreshedAt == nil || !d.RefreshedAt.Equal(collectNow) {
		t.Fatalf("after a refresh: %v", d.RefreshedAt)
	}
	gh.errs["WorkflowRuns"] = errors.New("boom")
	if err := s.Refresh(context.Background()); err == nil {
		t.Fatal("no error")
	}
	if d := mustDashboard(t, s); d.RefreshedAt == nil || !d.RefreshedAt.Equal(collectNow) {
		t.Fatalf("after a failed refresh: %v", d.RefreshedAt)
	}
}

func TestDashboardRefreshedAtDoesNotRaceWithRefresh(t *testing.T) {
	gh := newFakeGH()
	gh.addNight(1, 28, "FAILURE", "")
	s, _ := newTestService(t, gh, nil)
	mustRefresh(t, s)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			_ = s.Refresh(context.Background())
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
		}
		d, err := s.Dashboard()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := json.Marshal(d); err != nil {
			t.Fatal(err)
		}
	}
}
