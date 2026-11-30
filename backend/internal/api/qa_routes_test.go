package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/percona/obs-dashboard/internal/qa"
)

type stubQA struct {
	dash  qa.Dashboard
	err   error
	mark  qa.MarkRequest
	email string
	clear int64
}

func (s *stubQA) Dashboard() (qa.Dashboard, error) { return s.dash, s.err }
func (s *stubQA) Mark(email string, req qa.MarkRequest) error {
	s.email, s.mark = email, req
	return s.err
}
func (s *stubQA) Clear(email string, id int64) error {
	s.email, s.clear = email, id
	return s.err
}

func qaRouter(t *testing.T, svc QAService) (http.Handler, string) {
	t.Helper()
	return routerFull(t, nil, svc, nil)
}

const qaMarkBody = `{"key":{"pipeline":"pkg","project":"p","component":"c","label":"l","old_major":""},"major":"16","all_majors":true,"ticket":"PG-1","title":"t"}`

func TestQARouteDisabled(t *testing.T) {
	h, sid := releaseRouter(t, nil)
	rec := relCall(h, "GET", "/api/qa", "", "", "")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"enabled":false}` {
		t.Fatalf("GET = %d %q", rec.Code, rec.Body.String())
	}
	if rec := relCall(h, "POST", "/api/qa/known", qaMarkBody, dashOrigin, sid); rec.Code != 404 && rec.Code != 405 {
		t.Errorf("POST with feature off = %d", rec.Code)
	}
}

func TestQARoutePublicRead(t *testing.T) {
	h, _ := qaRouter(t, &stubQA{dash: qa.Dashboard{Enabled: true}})
	rec := relCall(h, "GET", "/api/qa", "", "", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("GET = %d %q", rec.Code, rec.Body.String())
	}
}

func TestQARouteReadErrorIs500(t *testing.T) {
	h, _ := qaRouter(t, &stubQA{err: http.ErrAbortHandler})
	rec := relCall(h, "GET", "/api/qa", "", "", "")
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "abort") {
		t.Fatalf("GET = %d %q", rec.Code, rec.Body.String())
	}
}

func TestQAMarkRequiresUser(t *testing.T) {
	stub := &stubQA{}
	h, sid := qaRouter(t, stub)
	if rec := relCall(h, "POST", "/api/qa/known", qaMarkBody, dashOrigin, ""); rec.Code != 401 {
		t.Errorf("POST without session = %d", rec.Code)
	}
	if rec := relCall(h, "DELETE", "/api/qa/known/1", "", dashOrigin, ""); rec.Code != 401 {
		t.Errorf("DELETE without session = %d", rec.Code)
	}
	if rec := relCall(h, "POST", "/api/qa/known", qaMarkBody, "https://evil.example", sid); rec.Code != 403 {
		t.Errorf("POST with bad origin = %d", rec.Code)
	}
	if rec := relCall(h, "POST", "/api/qa/known", qaMarkBody, dashOrigin, sid); rec.Code != 204 {
		t.Fatalf("POST = %d %q", rec.Code, rec.Body.String())
	}
	if stub.email != "alice@percona.com" || stub.mark.Ticket != "PG-1" || !stub.mark.AllMajors || stub.mark.Key.Pipeline != "pkg" {
		t.Errorf("stub = %+v", stub)
	}
	if rec := relCall(h, "DELETE", "/api/qa/known/7", "", dashOrigin, sid); rec.Code != 204 || stub.clear != 7 {
		t.Errorf("DELETE = %d clear=%d", rec.Code, stub.clear)
	}
	if rec := relCall(h, "DELETE", "/api/qa/known/x", "", dashOrigin, sid); rec.Code != 400 {
		t.Errorf("DELETE non-numeric = %d", rec.Code)
	}
}

func TestQAMarkBadInputIs400(t *testing.T) {
	h, sid := qaRouter(t, &stubQA{err: qa.ErrBadMark})
	if rec := relCall(h, "POST", "/api/qa/known", qaMarkBody, dashOrigin, sid); rec.Code != 400 {
		t.Errorf("ErrBadMark = %d", rec.Code)
	}
	if rec := relCall(h, "POST", "/api/qa/known", "{nope", dashOrigin, sid); rec.Code != 400 {
		t.Errorf("bad JSON = %d", rec.Code)
	}
	if rec := relCall(h, "POST", "/api/qa/known", `{"ticket":"`+strings.Repeat("a", 17<<10)+`"}`, dashOrigin, sid); rec.Code != 413 {
		t.Errorf("big body = %d", rec.Code)
	}
}

func TestQAClearUnknownIs404(t *testing.T) {
	h, sid := qaRouter(t, &stubQA{err: qa.ErrNoMark})
	if rec := relCall(h, "DELETE", "/api/qa/known/9", "", dashOrigin, sid); rec.Code != 404 {
		t.Errorf("DELETE = %d", rec.Code)
	}
}

func TestQAUnexpectedErrorIs500(t *testing.T) {
	h, sid := qaRouter(t, &stubQA{err: http.ErrAbortHandler})
	rec := relCall(h, "DELETE", "/api/qa/known/9", "", dashOrigin, sid)
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "abort") {
		t.Errorf("DELETE = %d %q", rec.Code, rec.Body.String())
	}
}
