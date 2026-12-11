package product

import (
	"database/sql"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/percona/obs-dashboard/internal/model"
	"github.com/percona/obs-dashboard/internal/store"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func newReg(t *testing.T) (*Registry, *sql.DB) {
	t.Helper()
	db := openDB(t)
	r, err := NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	return r, db
}

func ids(r *Registry) []string {
	var out []string
	for _, p := range r.List() {
		out = append(out, p.ID)
	}
	return out
}

func TestSeedOnEmpty(t *testing.T) {
	r, _ := newReg(t)
	want := []model.Product{
		{ID: "ppg", Label: "PPG", UnitLabel: "PostgreSQL"},
		{ID: "tools", Label: "Tools", UnitLabel: "Tool"},
	}
	if got := r.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if r.Default().ID != "ppg" {
		t.Fatalf("default %v", r.Default())
	}
}

func TestNoReseed(t *testing.T) {
	r, db := newReg(t)
	if err := r.Remove("ppg"); err != nil {
		t.Fatal(err)
	}
	r2, err := NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(r2); !reflect.DeepEqual(got, []string{"tools"}) {
		t.Fatalf("got %v", got)
	}
}

func TestMutationsPersist(t *testing.T) {
	r, db := newReg(t)
	if err := r.Add(model.Product{ID: "pxc", Label: "PXC", UnitLabel: "Cluster"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Update("tools", "Utilities", "Utility"); err != nil {
		t.Fatal(err)
	}
	if err := r.Move("pxc", true); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("ppg"); err != nil {
		t.Fatal(err)
	}
	r2, err := NewRegistry(db)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.Product{
		{ID: "pxc", Label: "PXC", UnitLabel: "Cluster"},
		{ID: "tools", Label: "Utilities", UnitLabel: "Utility"},
	}
	if got := r2.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if !r2.Has("pxc") || r2.Has("ppg") {
		t.Fatal("Has wrong")
	}
	if p, ok := r2.Get("tools"); !ok || p.Label != "Utilities" {
		t.Fatalf("Get %v %v", p, ok)
	}
}

func TestValidation(t *testing.T) {
	r, _ := newReg(t)
	for _, id := range []string{"", "Tools", "1x", "a b", "pr", "common", "ppgcommon", "release", "container", "tarball"} {
		if err := r.Add(model.Product{ID: id, Label: "L", UnitLabel: "U"}); !errors.Is(err, ErrInvalid) {
			t.Errorf("id %q: got %v", id, err)
		}
	}
	if err := r.Add(model.Product{ID: "ok", Label: "", UnitLabel: "U"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty label: %v", err)
	}
	if err := r.Add(model.Product{ID: "ok", Label: "L", UnitLabel: ""}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty unit: %v", err)
	}
	if err := r.Add(model.Product{ID: "ok", Label: "  ", UnitLabel: "U"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("blank label: %v", err)
	}
	if err := r.Update("ppg", " ", "U"); !errors.Is(err, ErrInvalid) {
		t.Errorf("update blank label: %v", err)
	}
	if err := r.Update("ppg", "", "U"); !errors.Is(err, ErrInvalid) {
		t.Errorf("update empty label: %v", err)
	}
	if err := r.Update("ppg", "L", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("update empty unit: %v", err)
	}
	if err := r.Add(model.Product{ID: "ppg", Label: "L", UnitLabel: "U"}); !errors.Is(err, ErrExists) {
		t.Errorf("dup: %v", err)
	}
	if err := r.Update("nope", "L", "U"); !errors.Is(err, ErrNotFound) {
		t.Errorf("update unknown: %v", err)
	}
	if err := r.Remove("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove unknown: %v", err)
	}
	if err := r.Move("nope", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("move unknown: %v", err)
	}
	if len(r.List()) != 2 {
		t.Fatalf("list changed: %v", r.List())
	}
}

func TestRemoveLast(t *testing.T) {
	r, _ := newReg(t)
	if err := r.Remove("tools"); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("ppg"); !errors.Is(err, ErrLast) {
		t.Fatalf("got %v", err)
	}
	if !r.Has("ppg") {
		t.Fatal("ppg gone")
	}
}

func TestMoveAtEnds(t *testing.T) {
	r, _ := newReg(t)
	if err := r.Move("ppg", true); err != nil {
		t.Fatal(err)
	}
	if err := r.Move("tools", false); err != nil {
		t.Fatal(err)
	}
	if got := ids(r); !reflect.DeepEqual(got, []string{"ppg", "tools"}) {
		t.Fatalf("got %v", got)
	}
	if err := r.Move("ppg", false); err != nil {
		t.Fatal(err)
	}
	if got := ids(r); !reflect.DeepEqual(got, []string{"tools", "ppg"}) {
		t.Fatalf("got %v", got)
	}
	if r.Default().ID != "tools" {
		t.Fatal("default should follow order")
	}
}

func TestOnChangeOnlyOnSuccess(t *testing.T) {
	r, _ := newReg(t)
	n := 0
	r.OnChange(func() { n++ })
	if err := r.Add(model.Product{ID: "Bad", Label: "L", UnitLabel: "U"}); err == nil {
		t.Fatal("expected error")
	}
	if err := r.Remove("nope"); err == nil {
		t.Fatal("expected error")
	}
	if n != 0 {
		t.Fatalf("hook ran %d times after failures", n)
	}
	if err := r.Add(model.Product{ID: "pxc", Label: "PXC", UnitLabel: "C"}); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("hook ran %d times", n)
	}
	if err := r.Remove("pxc"); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("hook ran %d times", n)
	}
}

func TestConcurrentReadWrite(t *testing.T) {
	r, _ := newReg(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					r.Has("pxc")
					r.List()
					r.Default()
				}
			}
		}()
	}
	for i := 0; i < 50; i++ {
		if err := r.Add(model.Product{ID: "pxc", Label: "PXC", UnitLabel: "C"}); err != nil {
			t.Fatal(err)
		}
		if err := r.Remove("pxc"); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	wg.Wait()
}

func TestLabelsAreTrimmed(t *testing.T) {
	r, _ := newReg(t)
	if err := r.Add(model.Product{ID: "ok", Label: " L ", UnitLabel: " U "}); err != nil {
		t.Fatal(err)
	}
	if p, _ := r.Get("ok"); p.Label != "L" || p.UnitLabel != "U" {
		t.Errorf("add stored %+v", p)
	}
	if err := r.Update("ok", " L2 ", " U2 "); err != nil {
		t.Fatal(err)
	}
	if p, _ := r.Get("ok"); p.Label != "L2" || p.UnitLabel != "U2" {
		t.Errorf("update stored %+v", p)
	}
}
