package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/percona/obs-dashboard/internal/cvereport"
	"github.com/percona/obs-dashboard/internal/store"
)

// cveReportHandler serves GET /api/cve/report: the staging work list and the
// released/staging comparison of one product (?product=, default product
// when absent), aggregated by cvereport. The cache is keyed by product id.
func cveReportHandler(db *sql.DB, cache *ttlCache[cvereport.Report], products ProductRegistry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		prod, ok := productQuery(w, r, products)
		if !ok {
			return
		}
		rep, err := cache.Get(r.Context(), prod, func(ctx context.Context) (cvereport.Report, error) {
			staging, err := store.QueryImageScans(db, prod+":staging")
			if err != nil {
				return cvereport.Report{}, err
			}
			released, err := store.QueryImageScans(db, prod+":releases")
			if err != nil {
				return cvereport.Report{}, err
			}
			versions, err := store.QueryContainerVersions(db)
			if err != nil {
				return cvereport.Report{}, err
			}
			return cvereport.Build(staging, released, versions, time.Now()), nil
		})
		if err != nil {
			slog.Error("api: cve report", "err", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	}
}
