package store_test

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/percona/obs-dashboard/internal/store"
)

func openQA(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func qaRun(id int64, attempt int, started time.Time) store.QARun {
	return store.QARun{
		ID: id, Attempt: attempt, Event: "schedule", Conclusion: "success",
		URL: "https://example.com/runs/1", StartedAt: started,
		FinishedAt: started.Add(time.Hour), Builds: []byte(`[]`),
	}
}

func TestQARunUpsertReplacesOnAttempt(t *testing.T) {
	db := openQA(t)
	t0 := time.Date(2026, 11, 1, 2, 0, 0, 0, time.UTC)
	if err := store.UpsertQARun(db, qaRun(1, 1, t0)); err != nil {
		t.Fatal(err)
	}
	r2 := qaRun(1, 2, t0)
	r2.Conclusion = "failure"
	r2.Builds = []byte(`[{"a":1}]`)
	if err := store.UpsertQARun(db, r2); err != nil {
		t.Fatal(err)
	}
	runs, err := store.QARuns(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("want 1 run, got %d", len(runs))
	}
	if runs[0].Attempt != 2 || runs[0].Conclusion != "failure" || string(runs[0].Builds) != `[{"a":1}]` {
		t.Errorf("row not replaced: %+v", runs[0])
	}
}

func TestQARunsNewestFirst(t *testing.T) {
	db := openQA(t)
	t0 := time.Date(2026, 11, 1, 2, 0, 0, 0, time.UTC)
	// A fractional time sorts oddly as text; newest-first must still hold.
	times := []time.Time{t0, t0.Add(48 * time.Hour), t0.Add(24*time.Hour + 500*time.Millisecond)}
	for i, ts := range times {
		if err := store.UpsertQARun(db, qaRun(int64(i+1), 1, ts)); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := store.QARuns(db)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	if !reflect.DeepEqual(ids, []int64{2, 3, 1}) {
		t.Errorf("order = %v, want [2 3 1]", ids)
	}
	if !runs[1].StartedAt.Equal(times[2]) || runs[1].StartedAt.Location() != time.UTC {
		t.Errorf("StartedAt = %v", runs[1].StartedAt)
	}
}

func TestQADeleteRunsBefore(t *testing.T) {
	db := openQA(t)
	t0 := time.Date(2026, 11, 1, 2, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if err := store.UpsertQARun(db, qaRun(int64(i+1), 1, t0.Add(time.Duration(i)*24*time.Hour))); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.DeleteQARunsBefore(db, t0.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	runs, _ := store.QARuns(db)
	if len(runs) != 2 || runs[0].ID != 3 || runs[1].ID != 2 {
		t.Errorf("runs after delete = %+v", runs)
	}
}

func TestQAJenkinsBuildRoundTrip(t *testing.T) {
	db := openQA(t)
	empty := []string{}
	some := []string{"el9", "deb12"}
	in := []store.QAJenkinsBuild{
		{URL: "https://j/1/", DurationS: 12.5, FailedPlatforms: nil},
		{URL: "https://j/2/", DurationS: 3, FailedPlatforms: &empty},
		{URL: "https://j/3/", DurationS: 4, FailedPlatforms: &some, Missing: true},
	}
	for _, b := range in {
		if err := store.UpsertQAJenkinsBuild(db, b); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.QAJenkinsBuilds(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d builds", len(got))
	}
	if got["https://j/1/"].FailedPlatforms != nil || got["https://j/1/"].DurationS != 12.5 {
		t.Errorf("nil case: %+v", got["https://j/1/"])
	}
	if p := got["https://j/2/"].FailedPlatforms; p == nil || len(*p) != 0 {
		t.Errorf("empty case: %+v", p)
	}
	b3 := got["https://j/3/"]
	if b3.FailedPlatforms == nil || !reflect.DeepEqual(*b3.FailedPlatforms, some) || !b3.Missing {
		t.Errorf("some case: %+v", b3)
	}
}

func TestQAPruneJenkinsBuilds(t *testing.T) {
	db := openQA(t)
	for _, u := range []string{"a", "b", "c"} {
		if err := store.UpsertQAJenkinsBuild(db, store.QAJenkinsBuild{URL: u}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.PruneQAJenkinsBuilds(db, map[string]bool{"a": true, "c": true}); err != nil {
		t.Fatal(err)
	}
	got, _ := store.QAJenkinsBuilds(db)
	if len(got) != 2 || got["a"].URL == "" || got["c"].URL == "" {
		t.Errorf("after prune: %+v", got)
	}
	if err := store.PruneQAJenkinsBuilds(db, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.QAJenkinsBuilds(db); len(got) != 0 {
		t.Errorf("empty keep should delete all, got %+v", got)
	}
}

func qaKF() store.QAKnownFailure {
	return store.QAKnownFailure{
		Pipeline: "pxc", Project: "pxc-80", Component: "core", Label: "t1",
		OldMajor: "8.0", Ticket: "PXC-1", Title: "first", MarkedBy: "a@x.com",
		MarkedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
	}
}

func TestQAKnownFailureUpsert(t *testing.T) {
	db := openQA(t)
	k := qaKF()
	if err := store.UpsertQAKnownFailure(db, k); err != nil {
		t.Fatal(err)
	}
	k.Ticket, k.Title, k.MarkedBy = "PXC-2", "second", "b@x.com"
	k.MarkedAt = k.MarkedAt.Add(time.Hour)
	if err := store.UpsertQAKnownFailure(db, k); err != nil {
		t.Fatal(err)
	}
	got, err := store.QAKnownFailures(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 row, got %d", len(got))
	}
	if got[0].Ticket != "PXC-2" || got[0].Title != "second" || got[0].MarkedBy != "b@x.com" || !got[0].MarkedAt.Equal(k.MarkedAt) {
		t.Errorf("not updated: %+v", got[0])
	}
}

func TestQAKnownFailureScopesCoexist(t *testing.T) {
	db := openQA(t)
	a := qaKF()
	b := qaKF()
	b.OldMajor, b.AllMajors, b.Ticket = "", true, "PXC-9"
	for _, k := range []store.QAKnownFailure{a, b} {
		if err := store.UpsertQAKnownFailure(db, k); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := store.QAKnownFailures(db)
	if len(got) != 2 {
		t.Fatalf("want 2 rows, got %d", len(got))
	}
	var all, one int
	for _, k := range got {
		if k.AllMajors {
			all++
		} else {
			one++
		}
	}
	if all != 1 || one != 1 {
		t.Errorf("all=%d one=%d", all, one)
	}
}

func TestQADeleteKnownFailureReturnsRow(t *testing.T) {
	db := openQA(t)
	if err := store.UpsertQAKnownFailure(db, qaKF()); err != nil {
		t.Fatal(err)
	}
	rows, _ := store.QAKnownFailures(db)
	got, err := store.DeleteQAKnownFailure(db, rows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ticket != "PXC-1" || got.Label != "t1" || got.ID != rows[0].ID {
		t.Errorf("returned %+v", got)
	}
	if rows, _ := store.QAKnownFailures(db); len(rows) != 0 {
		t.Errorf("row not deleted")
	}
	if _, err := store.DeleteQAKnownFailure(db, got.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("second delete err = %v, want sql.ErrNoRows", err)
	}
	if _, err := store.DeleteQAKnownFailure(db, 9999); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown id err = %v, want sql.ErrNoRows", err)
	}
}

func TestQAAuditAppend(t *testing.T) {
	db := openQA(t)
	a := store.QAAudit{
		At: time.Date(2026, 11, 2, 1, 0, 0, 0, time.FixedZone("CET", 3600)), Email: "a@x.com",
		Action: "mark", Pipeline: "pxc", Project: "pxc-80", Label: "t1", AllMajors: true, Ticket: "PXC-1",
	}
	if err := store.AddQAAudit(db, a); err != nil {
		t.Fatal(err)
	}
	if err := store.AddQAAudit(db, store.QAAudit{At: a.At, Email: "b", Action: "clear", Pipeline: "p", Project: "q", Label: "l", Ticket: "T"}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM qa_audit`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("count = %d, err %v", n, err)
	}
	var at, action string
	var all int
	if err := db.QueryRow(`SELECT at, action, all_majors FROM qa_audit WHERE email = 'a@x.com'`).Scan(&at, &action, &all); err != nil {
		t.Fatal(err)
	}
	if at != "2026-11-02T00:00:00Z" || action != "mark" || all != 1 {
		t.Errorf("row = %q %q %d", at, action, all)
	}
}

func TestQAOpenTwiceKeepsTables(t *testing.T) {
	path := t.TempDir() + "/qa.db"
	for i := 0; i < 2; i++ {
		db, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, tb := range []string{"qa_runs", "qa_jenkins_builds", "qa_known_failures", "qa_audit"} {
			var n int
			if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, tb).Scan(&n); err != nil || n != 1 {
				t.Fatalf("table %s missing (n=%d, err=%v)", tb, n, err)
			}
		}
		db.Close()
	}
}
