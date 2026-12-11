package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/percona/obs-dashboard/internal/hub"
	"github.com/percona/obs-dashboard/internal/model"
	"github.com/percona/obs-dashboard/internal/obs"
	"github.com/percona/obs-dashboard/internal/product"
	"github.com/percona/obs-dashboard/internal/store"
)

// ProductRegistry is the product list the API reads and edits.
type ProductRegistry interface {
	obs.ProductSet
	List() []model.Product
	Default() model.Product
	Add(model.Product) error
	Update(id, label, unitLabel string) error
	Remove(id string) error
	Move(id string, up bool) error
}

// productParam reads {product}; it answers 404 and returns false when the
// product is not in the list.
func productParam(w http.ResponseWriter, r *http.Request, products obs.ProductSet) (string, bool) {
	id := chi.URLParam(r, "product")
	if !products.Has(id) {
		http.Error(w, "unknown product", http.StatusNotFound)
		return "", false
	}
	return id, true
}

// productQuery reads ?product=. Absent means the default product; a value
// not in the list answers 404 and returns false.
func productQuery(w http.ResponseWriter, r *http.Request, products ProductRegistry) (string, bool) {
	id := r.URL.Query().Get("product")
	if id == "" {
		return products.Default().ID, true
	}
	if !products.Has(id) {
		http.Error(w, "unknown product", http.StatusNotFound)
		return "", false
	}
	return id, true
}

// requireProduct rejects requests whose {product} is not in the list.
func requireProduct(products obs.ProductSet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, ok := productParam(w, r, products); !ok {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type productEntry struct {
	model.Product
	Tiers []string `json:"tiers"`
}

func productsListHandler(db *sql.DB, products ProductRegistry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tiers, err := store.QueryProductTiers(db)
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		list := products.List()
		out := make([]productEntry, 0, len(list))
		for _, p := range list {
			e := productEntry{Product: p, Tiers: []string{}}
			for _, t := range []string{"devel", "staging", "releases"} {
				if tiers[p.ID][t] {
					e.Tiers = append(e.Tiers, t)
				}
			}
			out = append(out, e)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"products": out})
	}
}

// productError maps a registry error to its HTTP status and a one-line reason.
func productError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, product.ErrInvalid):
		code = http.StatusBadRequest
	case errors.Is(err, product.ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, product.ErrExists), errors.Is(err, product.ErrLast):
		code = http.StatusConflict
	default:
		slog.Error("api: products", "err", err)
		http.Error(w, "internal server error", code)
		return
	}
	http.Error(w, err.Error(), code)
}

// maxProductBody caps the request body of the product management routes.
const maxProductBody = 4 << 10

// storedProduct returns the product as the registry stored it (labels trimmed).
func storedProduct(products ProductRegistry, id string) model.Product {
	for _, p := range products.List() {
		if p.ID == id {
			return p
		}
	}
	return model.Product{ID: id}
}

// mountProductWrites registers the product management routes; the caller
// supplies the auth middleware. h gets a products_changed message after each
// successful mutation.
func mountProductWrites(r chi.Router, products ProductRegistry, h *hub.Hub) {
	changed := func() { h.Notify(hub.ProductsChanged()) }

	r.Post("/api/settings/products", func(w http.ResponseWriter, r *http.Request) {
		var p model.Product
		r.Body = http.MaxBytesReader(w, r.Body, maxProductBody)
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
			return
		}
		if err := products.Add(p); err != nil {
			productError(w, err)
			return
		}
		changed()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(storedProduct(products, p.ID))
	})

	r.Put("/api/settings/products/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Label     string `json:"label"`
			UnitLabel string `json:"unit_label"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxProductBody)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
			return
		}
		id := chi.URLParam(r, "id")
		if err := products.Update(id, body.Label, body.UnitLabel); err != nil {
			productError(w, err)
			return
		}
		changed()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(storedProduct(products, id))
	})

	r.Delete("/api/settings/products/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := products.Remove(chi.URLParam(r, "id")); err != nil {
			productError(w, err)
			return
		}
		changed()
		w.WriteHeader(http.StatusNoContent)
	})

	r.Post("/api/settings/products/{id}/move", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Direction string `json:"direction"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxProductBody)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || (body.Direction != "up" && body.Direction != "down") {
			http.Error(w, "direction must be up or down", http.StatusBadRequest)
			return
		}
		if err := products.Move(chi.URLParam(r, "id"), body.Direction == "up"); err != nil {
			productError(w, err)
			return
		}
		changed()
		w.WriteHeader(http.StatusNoContent)
	})
}
