package qa

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/percona/obs-dashboard/internal/store"
)

func goodMark() MarkRequest {
	return MarkRequest{
		Key:    Key{Pipeline: "pkg", Project: "ppg:staging:16:tde", Component: "pg_tde", Label: "pg16 tde", OldMajor: "15"},
		Major:  "16",
		Ticket: "PG-123",
		Title:  " flaky ",
	}
}

func markCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	ms, err := store.QAKnownFailures(db)
	if err != nil {
		t.Fatal(err)
	}
	return len(ms)
}

func auditActions(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT action FROM qa_audit ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func TestMarkStoresWildcardProjectForAllMajors(t *testing.T) {
	s, db := newTestService(t, &fakeGH{}, nil)
	req := goodMark()
	req.AllMajors = true
	if err := s.Mark("a@x.com", req); err != nil {
		t.Fatal(err)
	}
	ms, _ := store.QAKnownFailures(db)
	if len(ms) != 1 {
		t.Fatalf("marks = %d", len(ms))
	}
	m := ms[0]
	if m.Project != "ppg:staging:*:tde" || m.OldMajor != "" || !m.AllMajors || m.MarkedBy != "a@x.com" || m.Title != "flaky" {
		t.Errorf("mark = %+v", m)
	}
	if got := auditActions(t, db); len(got) != 1 || got[0] != "mark" {
		t.Errorf("audit = %v", got)
	}
}

func TestMarkThisMajorStoresKeyAsIs(t *testing.T) {
	s, db := newTestService(t, &fakeGH{}, nil)
	if err := s.Mark("a@x.com", goodMark()); err != nil {
		t.Fatal(err)
	}
	m, _ := store.QAKnownFailures(db)
	if len(m) != 1 || m[0].Project != "ppg:staging:16:tde" || m[0].OldMajor != "15" || m[0].Major != "16" || m[0].AllMajors ||
		m[0].Pipeline != "pkg" || m[0].Component != "pg_tde" || m[0].Label != "pg16 tde" || m[0].Ticket != "PG-123" {
		t.Errorf("mark = %+v", m)
	}
}

func TestMarkRejectsBadInput(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	cases := map[string]func(*MarkRequest){
		"empty ticket":    func(r *MarkRequest) { r.Ticket = "" },
		"ticket space":    func(r *MarkRequest) { r.Ticket = "PG 1" },
		"ticket slash":    func(r *MarkRequest) { r.Ticket = "a/b" },
		"ticket 65":       func(r *MarkRequest) { r.Ticket = long(65) },
		"title 201":       func(r *MarkRequest) { r.Title = long(201) },
		"empty pipeline":  func(r *MarkRequest) { r.Key.Pipeline = "" },
		"empty label":     func(r *MarkRequest) { r.Key.Label = "" },
		"long component":  func(r *MarkRequest) { r.Key.Component = long(301) },
		"empty major":     func(r *MarkRequest) { r.Major = "" },
		"non-digit major": func(r *MarkRequest) { r.Major = "1x" },
		"long major":      func(r *MarkRequest) { r.Major = "1234" },
	}
	for name, mut := range cases {
		t.Run(name, func(t *testing.T) {
			s, db := newTestService(t, &fakeGH{}, nil)
			req := goodMark()
			mut(&req)
			if err := s.Mark("a@x.com", req); !errors.Is(err, ErrBadMark) {
				t.Fatalf("err = %v, want ErrBadMark", err)
			}
			if n := markCount(t, db); n != 0 {
				t.Errorf("%d rows stored", n)
			}
			if a := auditActions(t, db); len(a) != 0 {
				t.Errorf("audit = %v", a)
			}
		})
	}
}

func TestMarkTwiceReplacesTicket(t *testing.T) {
	s, db := newTestService(t, &fakeGH{}, nil)
	req := goodMark()
	if err := s.Mark("a@x.com", req); err != nil {
		t.Fatal(err)
	}
	req.Ticket = "PG-999"
	if err := s.Mark("b@x.com", req); err != nil {
		t.Fatal(err)
	}
	ms, _ := store.QAKnownFailures(db)
	if len(ms) != 1 || ms[0].Ticket != "PG-999" || ms[0].MarkedBy != "b@x.com" {
		t.Errorf("marks = %+v", ms)
	}
	if got := auditActions(t, db); len(got) != 2 {
		t.Errorf("audit = %v", got)
	}
}

func TestClearDeletesAndAudits(t *testing.T) {
	s, db := newTestService(t, &fakeGH{}, nil)
	if err := s.Mark("a@x.com", goodMark()); err != nil {
		t.Fatal(err)
	}
	ms, _ := store.QAKnownFailures(db)
	if err := s.Clear("c@x.com", ms[0].ID); err != nil {
		t.Fatal(err)
	}
	if n := markCount(t, db); n != 0 {
		t.Errorf("%d rows left", n)
	}
	var email, ticket, project string
	if err := db.QueryRow(`SELECT email, ticket, project FROM qa_audit WHERE action = 'clear'`).Scan(&email, &ticket, &project); err != nil {
		t.Fatal(err)
	}
	if email != "c@x.com" || ticket != "PG-123" || project != "ppg:staging:16:tde" {
		t.Errorf("audit = %q %q %q", email, ticket, project)
	}
}

func TestClearUnknownID(t *testing.T) {
	s, db := newTestService(t, &fakeGH{}, nil)
	if err := s.Clear("a@x.com", 42); !errors.Is(err, ErrNoMark) {
		t.Fatalf("err = %v, want ErrNoMark", err)
	}
	if a := auditActions(t, db); len(a) != 0 {
		t.Errorf("audit = %v", a)
	}
}
