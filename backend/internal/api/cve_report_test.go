package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/percona/obs-dashboard/internal/cvereport"
	"github.com/percona/obs-dashboard/internal/model"
	"github.com/percona/obs-dashboard/internal/store"
)

func seedReportScan(t *testing.T, db *sql.DB, project string, ids ...string) {
	t.Helper()
	var findings []model.CveFinding
	for _, id := range ids {
		findings = append(findings, model.CveFinding{
			ID: id, PkgName: "openssl", InstalledVersion: "1", FixedVersion: "2",
			Severity: "HIGH", Class: "os-pkgs", Vendor: "Red Hat, Inc.", Src: "openssl",
		})
	}
	scan := model.CveScan{
		Repo: "ubi9", Arch: "x86_64", ImageRef: "img", ScannedAt: time.Now().UTC(),
		HighCount: len(ids), Findings: findings,
	}
	if err := store.UpsertCveScan(db, project, "pg", scan); err != nil {
		t.Fatalf("UpsertCveScan: %v", err)
	}
}

func TestCveReportHandler(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	h := cveReportHandler(db, newTTLCache[cvereport.Report](time.Minute), testProducts())

	// Empty DB: arrays are never null.
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/cve/report", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty: expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "null") {
		t.Fatalf("empty: body contains null: %s", body)
	}
	for _, want := range []string{`"ours":[]`, `"released":[]`} {
		if !strings.Contains(body, want) {
			t.Fatalf("empty: body missing %s: %s", want, body)
		}
	}

	seedReportScan(t, db, "ppg:staging:18:containers", "CVE-1")
	seedReportScan(t, db, "ppg:releases:18:containers", "CVE-1", "CVE-2")
	h = cveReportHandler(db, newTTLCache[cvereport.Report](time.Minute), testProducts())
	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/cve/report", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var rep cvereport.Report
	if err := json.NewDecoder(rec.Body).Decode(&rep); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(rep.Staging.BaseOS) != 1 {
		t.Fatalf("staging.base_os: expected 1 row, got %d", len(rep.Staging.BaseOS))
	}
	if len(rep.Released) != 1 || rep.Released[0].Total != 2 || rep.Released[0].FixedInStaging != 1 {
		t.Fatalf("released: unexpected %+v", rep.Released)
	}
}

func TestCveReportHandlerStoreError(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	db.Close()
	h := cveReportHandler(db, newTTLCache[cvereport.Report](time.Minute), testProducts())
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/api/cve/report", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestCveReportRoute(t *testing.T) {
	router := setupTestServer(t)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cve/report", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected JSON, got %q", ct)
	}
}

func reportFor(t *testing.T, h http.HandlerFunc, url string) (int, cvereport.Report) {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, url, nil))
	var rep cvereport.Report
	if rec.Code == http.StatusOK {
		if err := json.NewDecoder(rec.Body).Decode(&rep); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec.Code, rep
}

func TestCveReportByProduct(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	seedReportScan(t, db, "ppg:staging:18:containers", "CVE-P")
	seedReportScan(t, db, "tools:staging:percona-release", "CVE-T")
	seedReportScan(t, db, "tools:releases:percona-release", "CVE-T", "CVE-T2")
	h := cveReportHandler(db, newTTLCache[cvereport.Report](time.Minute), testProducts())

	code, rep := reportFor(t, h, "/api/cve/report?product=tools")
	if code != 200 {
		t.Fatalf("expected 200, got %d", code)
	}
	if len(rep.Staging.BaseOS) != 1 || rep.Staging.BaseOS[0].Entries[0].ID != "CVE-T" {
		t.Fatalf("staging must hold only tools scans: %+v", rep.Staging)
	}
	if len(rep.Released) != 1 || rep.Released[0].Total != 2 || rep.Released[0].FixedInStaging != 1 ||
		rep.Released[0].StagingProject != "tools:staging:percona-release" {
		t.Fatalf("released: %+v", rep.Released)
	}

	// No product: the default (ppg).
	_, rep = reportFor(t, h, "/api/cve/report")
	if len(rep.Staging.BaseOS) != 1 || rep.Staging.BaseOS[0].Entries[0].ID != "CVE-P" {
		t.Fatalf("default product must be ppg: %+v", rep.Staging)
	}

	if code, _ := reportFor(t, h, "/api/cve/report?product=nope"); code != http.StatusNotFound {
		t.Fatalf("unknown product: expected 404, got %d", code)
	}
}

func TestCveReportCachePerProduct(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	seedReportScan(t, db, "ppg:staging:18:containers", "CVE-P")
	seedReportScan(t, db, "tools:staging:x", "CVE-T")
	h := cveReportHandler(db, newTTLCache[cvereport.Report](time.Minute), testProducts())

	_, a := reportFor(t, h, "/api/cve/report?product=ppg")
	_, b := reportFor(t, h, "/api/cve/report?product=tools")
	if a.Staging.BaseOS[0].Entries[0].ID != "CVE-P" || b.Staging.BaseOS[0].Entries[0].ID != "CVE-T" {
		t.Fatalf("products must not share a cache entry: %+v / %+v", a.Staging, b.Staging)
	}
}

func TestCveScansByProduct(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	seedReportScan(t, db, "ppg:staging:18:containers", "CVE-P")
	seedReportScan(t, db, "tools:staging:x", "CVE-T")
	seedReportScan(t, db, "tools:releases:x", "CVE-T")
	seedReportScan(t, db, "tools:devel:x", "CVE-T")
	seedReportScan(t, db, "toolsbox:staging:x", "CVE-X")

	rec := httptest.NewRecorder()
	cveFindingsHandler(db, testProducts())(rec, httptest.NewRequest(http.MethodGet, "/api/cve/findings?product=tools", nil))
	var found []model.ImageCveScan
	if err := json.NewDecoder(rec.Body).Decode(&found); err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("expected tools staging+releases only, got %+v", found)
	}
	for _, s := range found {
		if s.Project != "tools:staging:x" && s.Project != "tools:releases:x" {
			t.Fatalf("unexpected project %s", s.Project)
		}
	}

	// Explicit project keeps today's behaviour, product ignored.
	rec = httptest.NewRecorder()
	cveFindingsHandler(db, testProducts())(rec, httptest.NewRequest(http.MethodGet, "/api/cve/findings?product=tools&project=ppg:staging", nil))
	found = nil
	_ = json.NewDecoder(rec.Body).Decode(&found)
	if len(found) != 1 || found[0].Project != "ppg:staging:18:containers" {
		t.Fatalf("explicit project: %+v", found)
	}

	rec = httptest.NewRecorder()
	cveFindingsHandler(db, testProducts())(rec, httptest.NewRequest(http.MethodGet, "/api/cve/findings?product=nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown product: %d", rec.Code)
	}

	// scans: product without project lists the package across both trees.
	rec = httptest.NewRecorder()
	cveScansHandler(db, testProducts())(rec, httptest.NewRequest(http.MethodGet, "/api/cve/scans?product=tools&package=pg", nil))
	if rec.Code != 200 {
		t.Fatalf("scans: %d", rec.Code)
	}
	var scans []model.CveScan
	_ = json.NewDecoder(rec.Body).Decode(&scans)
	if len(scans) != 2 {
		t.Fatalf("scans by product: expected 2, got %d", len(scans))
	}
	rec = httptest.NewRecorder()
	cveScansHandler(db, testProducts())(rec, httptest.NewRequest(http.MethodGet, "/api/cve/scans?product=nope&package=pg", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("scans unknown product: %d", rec.Code)
	}
}
