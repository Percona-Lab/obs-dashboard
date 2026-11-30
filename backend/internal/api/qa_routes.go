package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/percona/obs-dashboard/internal/qa"
)

// maxQABody caps request bodies of the QA routes.
const maxQABody = 16 << 10

// QAService is the part of *qa.Service the handlers call.
type QAService interface {
	Dashboard() (qa.Dashboard, error)
	Mark(email string, req qa.MarkRequest) error
	Clear(email string, id int64) error
}

// qaFail maps a service error to a status. Unexpected errors are logged and
// answered with a generic message.
func qaFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, qa.ErrBadMark):
		http.Error(w, "invalid mark", http.StatusBadRequest)
	case errors.Is(err, qa.ErrNoMark):
		http.Error(w, "not found", http.StatusNotFound)
	default:
		slog.Error("qa request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func qaDashboardHandler(svc QAService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			relJSON(w, http.StatusOK, map[string]bool{"enabled": false})
			return
		}
		d, err := svc.Dashboard()
		if err != nil {
			qaFail(w, r, err)
			return
		}
		relJSON(w, http.StatusOK, d)
	}
}

// mountQAWrites registers the QA writes; the caller has applied RequireUser
// and CheckOrigin.
func mountQAWrites(r chi.Router, svc QAService) {
	r.Post("/api/qa/known", func(w http.ResponseWriter, req *http.Request) {
		var body qa.MarkRequest
		req.Body = http.MaxBytesReader(w, req.Body, maxQABody)
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "invalid JSON body", http.StatusBadRequest)
			}
			return
		}
		if err := svc.Mark(relEmail(req), body); err != nil {
			qaFail(w, req, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	r.Delete("/api/qa/known/{id}", func(w http.ResponseWriter, req *http.Request) {
		id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
		if err != nil {
			http.Error(w, "id must be a number", http.StatusBadRequest)
			return
		}
		if err := svc.Clear(relEmail(req), id); err != nil {
			qaFail(w, req, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
