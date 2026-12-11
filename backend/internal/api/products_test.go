package api

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/percona/obs-dashboard/internal/auth"
	"github.com/percona/obs-dashboard/internal/hub"
	"github.com/percona/obs-dashboard/internal/model"
	"github.com/percona/obs-dashboard/internal/obs"
	"github.com/percona/obs-dashboard/internal/product"
	"github.com/percona/obs-dashboard/internal/store"
	"golang.org/x/oauth2"
)

// fakeRegistry is an in-memory ProductRegistry. err, when set, is returned
// by every mutation so the error-code mapping can be exercised.
type fakeRegistry struct {
	list  []model.Product
	err   error
	calls []string
}

func (f *fakeRegistry) Has(id string) bool {
	for _, p := range f.list {
		if p.ID == id {
			return true
		}
	}
	return false
}
func (f *fakeRegistry) List() []model.Product  { return append([]model.Product(nil), f.list...) }
func (f *fakeRegistry) Default() model.Product { return f.list[0] }
func (f *fakeRegistry) note(s string) error    { f.calls = append(f.calls, s); return f.err }
func (f *fakeRegistry) Add(p model.Product) error {
	if err := f.note("add:" + p.ID); err != nil {
		return err
	}
	f.list = append(f.list, p)
	return nil
}
func (f *fakeRegistry) Update(id, label, unit string) error {
	return f.note("update:" + id + ":" + label + ":" + unit)
}
func (f *fakeRegistry) Remove(id string) error { return f.note("remove:" + id) }
func (f *fakeRegistry) Move(id string, up bool) error {
	d := "down"
	if up {
		d = "up"
	}
	return f.note("move:" + id + ":" + d)
}

func newFakeRegistry() *fakeRegistry {
	return &fakeRegistry{list: []model.Product{
		{ID: "ppg", Label: "PPG", UnitLabel: "PostgreSQL"},
		{ID: "tools", Label: "Tools", UnitLabel: "Tool"},
	}}
}

func productsRouter(t *testing.T, reg ProductRegistry) (http.Handler, *sql.DB, *hub.Hub, string) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "obsboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	opts := auth.Options{PublicURL: dashOrigin, Admins: []string{"alice@percona.com"}, Provider: auth.NewProvider(oauth2.Config{}, nil)}
	sid, err := auth.NewStore(db).CreateSession("alice@percona.com", time.Now(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h := hub.New()
	obsClient := obs.SingleFleet(obs.NewClient(stubOBSServer(t).URL, "user", "pass"), "isv:percona")
	return NewRouter(db, h, obsClient, reg, fakeStatter{}, new(atomic.Bool), time.Duration(0), fakePollState{s: "active"}, auth.NewService(db, opts), nil, nil, nil, nil, nil, nil), db, h, sid
}

func seedPkg(t *testing.T, db *sql.DB, project, name string, release bool) {
	t.Helper()
	p := &model.Package{Project: project, Name: name, IsRelease: release}
	if err := store.UpsertPackageState(db, p, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func doJSON(h http.Handler, method, path, body, sid string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Origin", dashOrigin)
	if sid != "" {
		req.AddCookie(&http.Cookie{Name: "obsboard_session", Value: sid})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestProductsList(t *testing.T) {
	h, db, _, _ := productsRouter(t, newFakeRegistry())
	seedPkg(t, db, "ppg:devel:17", "a", false)
	seedPkg(t, db, "ppg:staging:17", "a", false)
	seedPkg(t, db, "ppg:releases:17", "a", true)
	// "tool" must not claim tools:* projects, nor "tools" claim tool:*.
	seedPkg(t, db, "tools:staging", "b", false)
	seedPkg(t, db, "tool:devel", "c", false)

	rec := callRec(h, http.MethodGet, "/api/products", "", "")
	if rec.Code != 200 {
		t.Fatalf("code %d", rec.Code)
	}
	var got struct {
		Products []struct {
			ID    string   `json:"id"`
			Label string   `json:"label"`
			Unit  string   `json:"unit_label"`
			Tiers []string `json:"tiers"`
		} `json:"products"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Products) != 2 || got.Products[0].ID != "ppg" || got.Products[1].ID != "tools" {
		t.Fatalf("products: %s", rec.Body)
	}
	if got.Products[0].Unit != "PostgreSQL" || got.Products[0].Label != "PPG" {
		t.Fatalf("fields: %s", rec.Body)
	}
	if strings.Join(got.Products[0].Tiers, ",") != "devel,staging,releases" {
		t.Fatalf("ppg tiers: %v", got.Products[0].Tiers)
	}
	if strings.Join(got.Products[1].Tiers, ",") != "staging" {
		t.Fatalf("tools tiers: %v", got.Products[1].Tiers)
	}
}

func TestProductsListNoTiersIsEmptyArray(t *testing.T) {
	h, _, _, _ := productsRouter(t, newFakeRegistry())
	rec := callRec(h, http.MethodGet, "/api/products", "", "")
	if !strings.Contains(rec.Body.String(), `"tiers":[]`) {
		t.Fatalf("want empty tiers array: %s", rec.Body)
	}
}

func TestProductsWritesNeedUser(t *testing.T) {
	reg := newFakeRegistry()
	h, _, _, _ := productsRouter(t, reg)
	for _, c := range []struct{ m, p, b string }{
		{"POST", "/api/settings/products", `{"id":"x","label":"X","unit_label":"x"}`},
		{"PUT", "/api/settings/products/ppg", `{"label":"X","unit_label":"x"}`},
		{"DELETE", "/api/settings/products/ppg", ""},
		{"POST", "/api/settings/products/ppg/move", `{"direction":"up"}`},
	} {
		if rec := doJSON(h, c.m, c.p, c.b, ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: %d", c.m, c.p, rec.Code)
		}
	}
	if len(reg.calls) != 0 {
		t.Fatalf("registry touched: %v", reg.calls)
	}
}

func TestProductsAddUpdateRemoveMove(t *testing.T) {
	reg := newFakeRegistry()
	h, _, hb, sid := productsRouter(t, reg)
	ch := make(chan []byte, 16)
	hb.Register((chan<- []byte)(ch))

	rec := doJSON(h, "POST", "/api/settings/products", `{"id":"mysql","label":"MySQL","unit_label":"Version"}`, sid)
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"id":"mysql"`) {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(h, "PUT", "/api/settings/products/mysql", `{"label":"MySQL 2","unit_label":"V"}`, sid); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(h, "POST", "/api/settings/products/mysql/move", `{"direction":"up"}`, sid); rec.Code != 204 {
		t.Fatalf("move up: %d", rec.Code)
	}
	if rec := doJSON(h, "POST", "/api/settings/products/mysql/move", `{"direction":"down"}`, sid); rec.Code != 204 {
		t.Fatalf("move down: %d", rec.Code)
	}
	if rec := doJSON(h, "POST", "/api/settings/products/mysql/move", `{"direction":"sideways"}`, sid); rec.Code != 400 {
		t.Fatalf("bad direction: %d", rec.Code)
	}
	if rec := doJSON(h, "DELETE", "/api/settings/products/mysql", "", sid); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	want := "add:mysql update:mysql:MySQL 2:V move:mysql:up move:mysql:down remove:mysql"
	if got := strings.Join(reg.calls, " "); got != want {
		t.Fatalf("calls %q want %q", got, want)
	}
	// Five successful mutations -> five products_changed messages.
	for i := 0; i < 5; i++ {
		select {
		case m := <-ch:
			if string(m) != `{"type":"products_changed","data":null}` {
				t.Fatalf("msg: %s", m)
			}
		default:
			t.Fatalf("missing SSE message %d", i)
		}
	}
	select {
	case m := <-ch:
		t.Fatalf("extra message: %s", m)
	default:
	}
}

func TestProductsErrorCodes(t *testing.T) {
	reg := newFakeRegistry()
	h, _, hb, sid := productsRouter(t, reg)
	ch := make(chan []byte, 16)
	hb.Register((chan<- []byte)(ch))
	for err, code := range map[error]int{
		product.ErrInvalid:  400,
		product.ErrNotFound: 404,
		product.ErrExists:   409,
		product.ErrLast:     409,
	} {
		reg.err = err
		rec := doJSON(h, "DELETE", "/api/settings/products/ppg", "", sid)
		if rec.Code != code {
			t.Errorf("%v: got %d want %d", err, rec.Code, code)
		}
		if body := strings.TrimSpace(rec.Body.String()); body == "" || strings.Contains(body, "\n") {
			t.Errorf("%v: body should be one line: %q", err, body)
		}
	}
	if rec := doJSON(h, "POST", "/api/settings/products", `not json`, sid); rec.Code != 400 {
		t.Errorf("bad json: %d", rec.Code)
	}
	select {
	case m := <-ch:
		t.Fatalf("failed mutation notified: %s", m)
	default:
	}
}

func TestBuildRoutesUnknownProduct404(t *testing.T) {
	h, _, _, _ := productsRouter(t, newFakeRegistry())
	for _, p := range []string{
		"/api/products/nope/staging/17/packages",
		"/api/products/nope/staging/17/events",
		"/api/products/nope/staging/17/repos",
	} {
		if rec := callRec(h, "GET", p, "", ""); rec.Code != 404 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if rec := callRec(h, "GET", "/api/products/tools/staging/_/packages", "", ""); rec.Code != 200 {
		t.Errorf("known product: %d", rec.Code)
	}
}

func TestReleasesRouteByProduct(t *testing.T) {
	h, db, _, _ := productsRouter(t, newFakeRegistry())
	seedPkg(t, db, "ppg:releases:17", "pg17", true)
	seedPkg(t, db, "tools:releases:percona-release", "pr", true)

	names := func(path string) []string {
		rec := callRec(h, "GET", path, "", "")
		if rec.Code != 200 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
		var pk []struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &pk); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, p := range pk {
			out = append(out, p.Name)
		}
		return out
	}
	if got := names("/api/releases/ppg/17/packages"); len(got) != 1 || got[0] != "pg17" {
		t.Fatalf("ppg: %v", got)
	}
	if got := names("/api/releases/tools/percona-release/packages"); len(got) != 1 || got[0] != "pr" {
		t.Fatalf("tools: %v", got)
	}
	for _, s := range []string{"packages", "repos", "artifacts"} {
		if rec := callRec(h, "GET", "/api/releases/nope/17/"+s, "", ""); rec.Code != 404 {
			t.Errorf("unknown %s: %d", s, rec.Code)
		}
	}
}

func TestProductQueryDefault(t *testing.T) {
	reg := newFakeRegistry()
	for _, c := range []struct {
		q    string
		ok   bool
		want string
		code int
	}{
		{"", true, "ppg", 200},
		{"?product=tools", true, "tools", 200},
		{"?product=nope", false, "", 404},
	} {
		rec := httptest.NewRecorder()
		got, ok := productQuery(rec, httptest.NewRequest("GET", "/x"+c.q, nil), reg)
		if ok != c.ok || got != c.want || rec.Code != c.code {
			t.Errorf("%q: got (%q,%v,%d)", c.q, got, ok, rec.Code)
		}
	}
}

func testProducts() ProductRegistry { return newFakeRegistry() }

func realRegistry(t *testing.T) *product.Registry {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "reg.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	reg, err := product.NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestProductsWritesReturnTrimmedStoredProduct(t *testing.T) {
	h, _, _, sid := productsRouter(t, realRegistry(t))
	rec := doJSON(h, "POST", "/api/settings/products", `{"id":"mysql","label":"  MySQL ","unit_label":" Version  "}`, sid)
	var got model.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 201 {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if got.Label != "MySQL" || got.UnitLabel != "Version" {
		t.Errorf("POST returned %+v, want trimmed", got)
	}
	rec = doJSON(h, "PUT", "/api/settings/products/mysql", `{"label":" My ","unit_label":" V "}`, sid)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Label != "My" || got.UnitLabel != "V" {
		t.Errorf("PUT returned %d %s, want trimmed", rec.Code, rec.Body)
	}
	if rec := doJSON(h, "POST", "/api/settings/products", `{"id":"blank","label":"   ","unit_label":"U"}`, sid); rec.Code != http.StatusBadRequest {
		t.Errorf("whitespace-only label: %d, want 400", rec.Code)
	}
}

func TestProductsWriteBodyIsCapped(t *testing.T) {
	h, _, _, sid := productsRouter(t, newFakeRegistry())
	big := `{"id":"x","label":"` + strings.Repeat("a", 8<<10) + `","unit_label":"U"}`
	if rec := doJSON(h, "POST", "/api/settings/products", big, sid); rec.Code != http.StatusBadRequest {
		t.Errorf("oversized body: %d, want 400", rec.Code)
	}
}
