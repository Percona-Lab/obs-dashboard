// Package product holds the runtime-editable list of products the dashboard tracks.
package product

import (
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/percona/obs-dashboard/internal/model"
	"github.com/percona/obs-dashboard/internal/store"
)

var (
	ErrInvalid  = errors.New("invalid product")
	ErrExists   = errors.New("product already exists")
	ErrNotFound = errors.New("product not found")
	ErrLast     = errors.New("cannot remove the last product")
)

var idRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// reserved ids collide with project-name shapes the classifier understands.
var reserved = map[string]bool{"pr": true, "common": true, "ppgcommon": true,
	"release": true, "container": true, "tarball": true}

var seed = []model.Product{
	{ID: "ppg", Label: "PPG", UnitLabel: "PostgreSQL"},
	{ID: "tools", Label: "Tools", UnitLabel: "Tool"},
}

// Registry is a persisted, ordered product list safe for concurrent use.
type Registry struct {
	db   *sql.DB
	mu   sync.Mutex // serialises mutations
	list atomic.Pointer[[]model.Product]
	hook atomic.Pointer[func()]
}

// NewRegistry loads the stored products, seeding the defaults when none exist.
func NewRegistry(db *sql.DB) (*Registry, error) {
	list, err := store.LoadProducts(db)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		list = slices.Clone(seed)
		if err := store.SaveProducts(db, list); err != nil {
			return nil, err
		}
	}
	r := &Registry{db: db}
	r.list.Store(&list)
	return r, nil
}

func validate(p model.Product) error {
	if !idRe.MatchString(p.ID) || reserved[p.ID] || p.Label == "" || p.UnitLabel == "" {
		return ErrInvalid
	}
	return nil
}

// List returns a copy of the products in order.
func (r *Registry) List() []model.Product { return slices.Clone(*r.list.Load()) }

func (r *Registry) Has(id string) bool {
	_, ok := r.Get(id)
	return ok
}

func (r *Registry) Get(id string) (model.Product, bool) {
	for _, p := range *r.list.Load() {
		if p.ID == id {
			return p, true
		}
	}
	return model.Product{}, false
}

// Default is the first product in the list.
func (r *Registry) Default() model.Product { return (*r.list.Load())[0] }

// OnChange sets the single hook called after each successful mutation.
func (r *Registry) OnChange(fn func()) { r.hook.Store(&fn) }

func (r *Registry) Add(p model.Product) error {
	p.Label, p.UnitLabel = strings.TrimSpace(p.Label), strings.TrimSpace(p.UnitLabel)
	if err := validate(p); err != nil {
		return err
	}
	return r.mutate(func(l []model.Product) ([]model.Product, error) {
		if slices.ContainsFunc(l, func(x model.Product) bool { return x.ID == p.ID }) {
			return nil, ErrExists
		}
		return append(l, p), nil
	})
}

func (r *Registry) Update(id, label, unitLabel string) error {
	label, unitLabel = strings.TrimSpace(label), strings.TrimSpace(unitLabel)
	if label == "" || unitLabel == "" {
		return ErrInvalid
	}
	return r.mutate(func(l []model.Product) ([]model.Product, error) {
		i := indexOf(l, id)
		if i < 0 {
			return nil, ErrNotFound
		}
		l[i].Label, l[i].UnitLabel = label, unitLabel
		return l, nil
	})
}

func (r *Registry) Remove(id string) error {
	return r.mutate(func(l []model.Product) ([]model.Product, error) {
		i := indexOf(l, id)
		if i < 0 {
			return nil, ErrNotFound
		}
		if len(l) == 1 {
			return nil, ErrLast
		}
		return slices.Delete(l, i, i+1), nil
	})
}

// Move shifts a product one place up or down; at either end it does nothing.
func (r *Registry) Move(id string, up bool) error {
	return r.mutate(func(l []model.Product) ([]model.Product, error) {
		i := indexOf(l, id)
		if i < 0 {
			return nil, ErrNotFound
		}
		j := i + 1
		if up {
			j = i - 1
		}
		if j < 0 || j >= len(l) {
			return l, nil
		}
		l[i], l[j] = l[j], l[i]
		return l, nil
	})
}

func indexOf(l []model.Product, id string) int {
	return slices.IndexFunc(l, func(p model.Product) bool { return p.ID == id })
}

// mutate applies fn to a copy of the list, persists it, swaps it in, then runs the hook.
func (r *Registry) mutate(fn func([]model.Product) ([]model.Product, error)) error {
	r.mu.Lock()
	next, err := fn(slices.Clone(*r.list.Load()))
	if err == nil {
		err = store.SaveProducts(r.db, next)
	}
	if err != nil {
		r.mu.Unlock()
		return err
	}
	r.list.Store(&next)
	r.mu.Unlock()
	if h := r.hook.Load(); h != nil {
		(*h)()
	}
	return nil
}
