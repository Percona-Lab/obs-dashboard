package store

import (
	"reflect"
	"testing"

	"github.com/percona/obs-dashboard/internal/model"
)

func TestSaveLoadProductsKeepsOrder(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	want := []model.Product{{ID: "b", Label: "B", UnitLabel: "Bu"}, {ID: "a", Label: "A", UnitLabel: "Au"}}
	if err := SaveProducts(db, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadProducts(db)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// Saving replaces all rows.
	if err := SaveProducts(db, want[:1]); err != nil {
		t.Fatal(err)
	}
	got, _ = LoadProducts(db)
	if len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestLoadProductsEmpty(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := LoadProducts(db)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
