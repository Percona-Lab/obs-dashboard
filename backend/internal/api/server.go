package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/percona/obs-dashboard/internal/auth"
	"github.com/percona/obs-dashboard/internal/cvereport"
	"github.com/percona/obs-dashboard/internal/hub"
	"github.com/percona/obs-dashboard/internal/obs"
	"github.com/percona/obs-dashboard/internal/upgrade"
)

// stripCallbackQuery keeps the OAuth code/state out of request logs: chi's
// Logger prints RequestURI, so for /auth/callback it is cut to the path.
// URL.RawQuery is untouched, so handlers still read the query.
func stripCallbackQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/auth/callback") {
			r2 := r.Clone(r.Context())
			r2.RequestURI = r.URL.Path
			r = r2
		}
		next.ServeHTTP(w, r)
	})
}

// PresenceGate is what the router needs from the idle-mode gate:
// heartbeats in, polling state out.
type PresenceGate interface {
	Beater
	PollState
}

// CveRescanner queues a rescan of the images that currently carry CVEs.
type CveRescanner interface {
	RescanVulnerable() (int, error)
}

// NewRouter creates the chi router with all API routes registered. authSvc
// gates state-changing routes; reads stay public.
func NewRouter(db *sql.DB, h *hub.Hub, fleet *obs.Fleet, products ProductRegistry, ws Statter, telemetryEnabled *atomic.Bool, telemetryInterval time.Duration, gate PresenceGate, authSvc *auth.Service, upg *upgrade.Manager, rescan CveRescanner, rel ReleaseService, qaSvc QAService, ghc GitHubChecker, logs LogSource) http.Handler {
	r := chi.NewRouter()
	r.Use(stripCallbackQuery)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	// All API requests are user-initiated: they bypass the OBS client's
	// background rate limiter so users never queue behind polling traffic.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(obs.Interactive(req.Context())))
		})
	})
	r.Use(authSvc.LoadUser)
	authSvc.Mount(r)
	r.Get("/healthz", healthzHandler)
	releaseArtifacts := newReleaseArtifactsCache(10 * time.Minute)
	metadataCache := newBinaryListCache(5 * time.Minute)
	overview := newTTLCache[OverviewSnapshot](60 * time.Second)
	cveReport := newTTLCache[cvereport.Report](30 * time.Second)

	r.Get("/api/products", productsListHandler(db, products))

	r.Route("/api/products/{product}/{tier}/{version}", func(r chi.Router) {
		r.Use(requireProduct(products))
		r.Get("/packages", packagesHandler(db))
		r.Get("/events", eventsHandler(db))
		r.Get("/repos", reposHandler(db))
	})

	r.Route("/api/releases/{product}/{version}", func(r chi.Router) {
		r.Use(requireProduct(products))
		r.Get("/packages", releasesPackagesHandler(db))
		r.Get("/repos", releasesReposHandler(db))
		r.Get("/artifacts", releaseArtifactsHandler(db, fleet, releaseArtifacts))
	})

	r.Get("/api/pr/packages", prPackagesHandler(db))

	r.Route("/api/pr/{pr}/{version}", func(r chi.Router) {
		r.Get("/packages", prContextPackagesHandler(db))
		r.Get("/events", prContextEventsHandler(db))
		r.Get("/repos", prReposHandler(db))
	})

	r.Get("/api/stream", streamHandler(h))
	r.Get("/api/binaries", binariesHandler(fleet))
	r.Post("/api/artifacts/metadata", artifactMetadataHandler(fleet, metadataCache))

	r.Get("/api/instances", instancesHandler(fleet))

	r.Get("/api/telemetry", telemetryStatusHandler(telemetryEnabled, telemetryInterval))
	r.Post("/api/presence", presenceHandler(gate))

	r.Get("/api/metrics", metricsHandler(fleet, ws, h, db, gate))

	r.Get("/api/overview", overviewHandler(db, products, fleet.Default().Slug, overview))
	r.Get("/api/cve/scans", cveScansHandler(db, products))
	r.Get("/api/cve/findings", cveFindingsHandler(db, products))
	r.Get("/api/cve/report", cveReportHandler(db, cveReport, products))
	r.Get("/api/qa", qaDashboardHandler(qaSvc))

	// State-changing actions: signed-in, allowlisted users only.
	r.Group(func(r chi.Router) {
		r.Use(authSvc.RequireUser, authSvc.CheckOrigin)
		mountProductWrites(r, products, h)
		r.Post("/api/rebuild", rebuildHandler(fleet))
		r.Post("/api/telemetry", telemetrySetHandler(telemetryEnabled))
		if rescan != nil {
			r.Post("/api/cve/rescan", cveRescanHandler(rescan))
		}
		if qaSvc != nil {
			mountQAWrites(r, qaSvc)
		}
	})

	// Upgrades are an admin matter: even reads need a signed-in user.
	if upg != nil {
		r.Group(func(r chi.Router) {
			r.Use(authSvc.RequireUser)
			r.Get("/api/upgrades", upgradesListHandler(upg))
			r.With(authSvc.CheckOrigin).Post("/api/upgrades/check", upgradesCheckHandler(upg))
			r.With(authSvc.CheckOrigin).Post("/api/upgrades/{version}/apply", upgradesApplyHandler(upg))
		})
	}

	// Release tab: always signed-in. Status is registered even when the
	// feature is off so the frontend can hide the tab.
	r.Group(func(r chi.Router) {
		r.Use(authSvc.RequireUser)
		r.Get("/api/release/status", releaseStatusHandler(rel != nil))
		if ghc != nil {
			r.Get("/api/release/github", releaseGitHubHandler(ghc))
		}
		if rel != nil {
			mountRelease(r, rel, products, authSvc.CheckOrigin)
		}
	})

	// The server log is an admin matter too: signed-in users only, and it
	// never travels on the public /api/stream.
	if logs != nil {
		r.Group(func(r chi.Router) {
			r.Use(authSvc.RequireUser)
			r.Get("/api/logs/stream", logStreamHandler(logs, func(r *http.Request) bool {
				_, ok := authSvc.EmailFor(r)
				return ok
			}))
		})
	}
	return r
}

func streamHandler(h *hub.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.Header().Set("Connection", "keep-alive")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		ch := make(chan []byte, 16)
		h.Register((chan<- []byte)(ch))
		defer h.Unregister((chan<- []byte)(ch))

		fmt.Fprint(w, ": connected\n\n")
		flusher.Flush()

		heartbeat := time.NewTicker(25 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-heartbeat.C:
				fmt.Fprint(w, ": ping\n\n")
				flusher.Flush()
			case payload := <-ch:
				fmt.Fprintf(w, "data: %s\n\n", payload)
				flusher.Flush()
			}
		}
	}
}
