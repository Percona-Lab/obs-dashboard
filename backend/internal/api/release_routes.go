package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/percona/obs-dashboard/internal/auth"
	"github.com/percona/obs-dashboard/internal/release"
)

// maxReleaseBody caps request bodies of the release routes.
const maxReleaseBody = 256 << 10

// GitHubChecker reports the state of the GitHub connection.
type GitHubChecker interface {
	Check(ctx context.Context) release.ConnStatus
}

func releaseGitHubHandler(ghc GitHubChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		relJSON(w, http.StatusOK, ghc.Check(r.Context()))
	}
}

// ReleaseService is the part of *release.Service the handlers call.
type ReleaseService interface {
	Snapshot(ctx context.Context) (release.Snapshot, error)
	Units(ctx context.Context) ([]release.UnitRow, error)
	History(ctx context.Context, page int) ([]release.HistoryRow, bool, error)
	Cut(ctx context.Context, email string, units []string) (string, error)
	SaveChangelog(ctx context.Context, email, id, head, unit, section string) (string, error)
	ResetChangelog(ctx context.Context, email, id, head, unit string) (string, error)
	ApproveChangelog(ctx context.Context, email, id, head string) error
	RetrySync(ctx context.Context, email, id, head string) error
	ApproveQA(ctx context.Context, email, id, head string, kinds []string) error
	RetryQA(ctx context.Context, email, id, head string) error
	SkipQA(ctx context.Context, email, id, head string) error
	RerunQA(ctx context.Context, email, id, head, lane string) error
	Recut(ctx context.Context, email, id, head string) error
	Release(ctx context.Context, email, id, head string, confirmFailed bool) error
	RetryRelease(ctx context.Context, email, id string) error
	Abandon(ctx context.Context, email, id, head string) error
	FreezeStates(ctx context.Context) ([]release.UnitFreeze, error)
	SetFreeze(ctx context.Context, email, action string, units []string) error
}

const githubFailed = "github request failed"

// relFail maps a service error to a status. Details of unexpected errors are
// logged, never returned.
func relFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, release.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, release.ErrConflict):
		msg := "conflict"
		var ce *release.ConflictError
		if errors.As(err, &ce) {
			msg = ce.Msg
		}
		http.Error(w, msg, http.StatusConflict)
	case errors.Is(err, release.ErrBadRequest):
		msg := strings.TrimPrefix(err.Error(), release.ErrBadRequest.Error()+": ")
		http.Error(w, msg, http.StatusBadRequest)
	default:
		slog.Error("release request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		http.Error(w, githubFailed, http.StatusBadGateway)
	}
}

func relJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// relBody decodes the capped JSON body; an empty body is the zero value.
func relBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxReleaseBody)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil && !errors.Is(err, io.EOF) {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "invalid JSON body", http.StatusBadRequest)
		}
		return false
	}
	return true
}

func relEmail(r *http.Request) string {
	email, _ := auth.UserFrom(r.Context())
	return email
}

func releaseStatusHandler(enabled bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		relJSON(w, http.StatusOK, map[string]bool{"enabled": enabled})
	}
}

// inProduct reports whether a unit name belongs to a product: it is the
// product id or starts with "<product>:", compared as whole segments.
func inProduct(unit, product string) bool {
	return unit == product || strings.HasPrefix(unit, product+":")
}

// releaseInProduct keeps a release when one of its units belongs to the
// product. A release that lists no units belongs to the default product.
func releaseInProduct(rel release.Release, product string, isDefault bool) bool {
	n := len(rel.Units) + len(rel.CutUnits)
	for _, u := range rel.Units {
		if inProduct(u.Unit, product) {
			return true
		}
	}
	for _, u := range rel.CutUnits {
		if inProduct(u, product) {
			return true
		}
	}
	return n == 0 && isDefault
}

// mountRelease registers the release routes; the caller has applied RequireUser.
func mountRelease(r chi.Router, svc ReleaseService, products ProductRegistry, origin func(http.Handler) http.Handler) {
	r.Get("/api/release/units", func(w http.ResponseWriter, req *http.Request) {
		product, ok := productQuery(w, req, products)
		if !ok {
			return
		}
		units, err := svc.Units(req.Context())
		if err != nil {
			relFail(w, req, err)
			return
		}
		kept := []release.UnitRow{}
		for _, u := range units {
			if inProduct(u.Unit, product) {
				kept = append(kept, u)
			}
		}
		units = kept
		relJSON(w, http.StatusOK, map[string]any{"units": units})
	})
	r.Get("/api/release/releases", func(w http.ResponseWriter, req *http.Request) {
		product, ok := productQuery(w, req, products)
		if !ok {
			return
		}
		snap, err := svc.Snapshot(req.Context())
		if err != nil {
			relFail(w, req, err)
			return
		}
		isDefault := product == products.Default().ID
		kept := []release.Release{}
		for _, rel := range snap.Releases {
			if releaseInProduct(rel, product, isDefault) {
				kept = append(kept, rel)
			}
		}
		snap.Releases = kept
		relJSON(w, http.StatusOK, snap)
	})
	r.Get("/api/release/history", func(w http.ResponseWriter, req *http.Request) {
		product, ok := productQuery(w, req, products)
		if !ok {
			return
		}
		page := 1
		if q := req.URL.Query().Get("page"); q != "" {
			n, err := strconv.Atoi(q)
			if err != nil || n < 1 {
				http.Error(w, "page must be a positive number", http.StatusBadRequest)
				return
			}
			page = n
		}
		rows, more, err := svc.History(req.Context(), page)
		if err != nil {
			relFail(w, req, err)
			return
		}
		isDefault := product == products.Default().ID
		kept := []release.HistoryRow{}
		for _, row := range rows {
			if inProduct(row.Unit, product) || (row.Unit == "" && isDefault) {
				kept = append(kept, row)
			}
		}
		rows = kept
		relJSON(w, http.StatusOK, map[string]any{"rows": rows, "more": more})
	})

	r.Get("/api/release/freeze", func(w http.ResponseWriter, req *http.Request) {
		product, ok := productQuery(w, req, products)
		if !ok {
			return
		}
		units, err := svc.FreezeStates(req.Context())
		if err != nil {
			relFail(w, req, err)
			return
		}
		kept := []release.UnitFreeze{}
		for _, u := range units {
			if inProduct(u.Unit, product) {
				kept = append(kept, u)
			}
		}
		units = kept
		relJSON(w, http.StatusOK, map[string]any{"units": units})
	})
	r.With(origin).Post("/api/release/freeze", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Action string   `json:"action"`
			Units  []string `json:"units"`
		}
		if !relBody(w, req, &body) {
			return
		}
		if err := svc.SetFreeze(req.Context(), relEmail(req), body.Action, body.Units); err != nil {
			relFail(w, req, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	r.With(origin).Post("/api/release/releases", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Units []string `json:"units"`
		}
		if !relBody(w, req, &body) {
			return
		}
		id, err := svc.Cut(req.Context(), relEmail(req), body.Units)
		if err != nil {
			relFail(w, req, err)
			return
		}
		relJSON(w, http.StatusCreated, map[string]string{"id": id})
	})
	r.With(origin).Put("/api/release/releases/{id}/changelog", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Head    string `json:"head"`
			Unit    string `json:"unit"`
			Section string `json:"section"`
		}
		if !relBody(w, req, &body) {
			return
		}
		head, err := svc.SaveChangelog(req.Context(), relEmail(req), chi.URLParam(req, "id"), body.Head, body.Unit, body.Section)
		if err != nil {
			relFail(w, req, err)
			return
		}
		relJSON(w, http.StatusOK, map[string]string{"head": head})
	})
	r.With(origin).Post("/api/release/releases/{id}/changelog/reset", func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			Head string `json:"head"`
			Unit string `json:"unit"`
		}
		if !relBody(w, req, &body) {
			return
		}
		head, err := svc.ResetChangelog(req.Context(), relEmail(req), chi.URLParam(req, "id"), body.Head, body.Unit)
		if err != nil {
			relFail(w, req, err)
			return
		}
		relJSON(w, http.StatusOK, map[string]string{"head": head})
	})
	r.With(origin).Post("/api/release/releases/{id}/{action}", func(w http.ResponseWriter, req *http.Request) {
		id, action := chi.URLParam(req, "id"), chi.URLParam(req, "action")
		switch action {
		case "approve-changelog", "retry-sync", "approve-qa", "retry-qa", "skip-qa", "rerun-qa", "recut", "release", "retry-release", "abandon":
		default:
			http.NotFound(w, req)
			return
		}
		var body struct {
			Head          string   `json:"head"`
			ConfirmFailed bool     `json:"confirm_failed"`
			Lane          string   `json:"lane"`  // rerun-qa: the lane, "" for every failed one
			Kinds         []string `json:"kinds"` // approve-qa: the QA kinds to start
		}
		if !relBody(w, req, &body) {
			return
		}
		ctx, email := req.Context(), relEmail(req)
		var err error
		switch action {
		case "approve-changelog":
			err = svc.ApproveChangelog(ctx, email, id, body.Head)
		case "retry-sync":
			err = svc.RetrySync(ctx, email, id, body.Head)
		case "approve-qa":
			err = svc.ApproveQA(ctx, email, id, body.Head, body.Kinds)
		case "retry-qa":
			err = svc.RetryQA(ctx, email, id, body.Head)
		case "skip-qa":
			err = svc.SkipQA(ctx, email, id, body.Head)
		case "rerun-qa":
			err = svc.RerunQA(ctx, email, id, body.Head, body.Lane)
		case "recut":
			err = svc.Recut(ctx, email, id, body.Head)
		case "release":
			err = svc.Release(ctx, email, id, body.Head, body.ConfirmFailed)
		case "retry-release":
			err = svc.RetryRelease(ctx, email, id)
		case "abandon":
			err = svc.Abandon(ctx, email, id, body.Head)
		}
		if err != nil {
			relFail(w, req, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
