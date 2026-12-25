package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed all:web/dist
var distFS embed.FS

type App struct {
	cfg       Config
	store     *Store
	client    *SDClient
	hub       *Hub
	startedAt time.Time // process boot time; the Generate queue strip is session-scoped to this

	catMu  sync.Mutex
	cat    Catalog
	catAt  time.Time
	catSet bool
}

// getCatalog returns the sanitized sd.cpp catalog, cached for 30s.
// refresh=true forces a server rescan (POST /sdcpp/v1/models/refresh).
func (a *App) getCatalog(refresh bool) Catalog {
	a.catMu.Lock()
	defer a.catMu.Unlock()
	if a.catSet && !refresh && time.Since(a.catAt) < 30*time.Second {
		return a.cat
	}
	c := a.client.FetchCatalog(refresh)
	// only cache successful fetches; an unreachable server should retry soon
	if c.Reachable {
		a.cat, a.catAt, a.catSet = c, time.Now(), true
	}
	return c
}

func main() {
	cfg := loadConfig()
	store, err := OpenStore(cfg.DataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	app := &App{
		cfg:       cfg,
		store:     store,
		client:    NewSDClient(cfg.SdcppBaseURL, cfg.SdcppAPIKey),
		hub:       newHub(),
		startedAt: time.Now(),
	}
	app.importOrphanOutputs()
	go app.workerLoop()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", app.handleHealth)
	mux.HandleFunc("GET /api/catalog", app.handleCatalog)
	mux.HandleFunc("POST /api/jobs", app.handleCreateJob)
	mux.HandleFunc("GET /api/jobs", app.handleListJobs)
	mux.HandleFunc("GET /api/jobs/{id}", app.handleGetJob)
	mux.HandleFunc("POST /api/jobs/{id}/cancel", app.handleCancelJob)
	mux.HandleFunc("POST /api/jobs/{id}/retry", app.handleRetryJob)
	mux.HandleFunc("DELETE /api/jobs/{id}", app.handleDeleteJob)
	mux.HandleFunc("GET /api/images", app.handleListImages)
	mux.HandleFunc("GET /api/images/{id}", app.handleGetImage)
	mux.HandleFunc("GET /api/images/{id}/file", app.handleImageFile)
	mux.HandleFunc("GET /api/images/{id}/thumb", app.handleImageThumb)
	mux.HandleFunc("DELETE /api/images/{id}", app.handleDeleteImage)
	mux.HandleFunc("GET /api/presets", app.handleListPresets)
	mux.HandleFunc("POST /api/presets", app.handleCreatePreset)
	mux.HandleFunc("PUT /api/presets/{id}", app.handleUpdatePreset)
	mux.HandleFunc("DELETE /api/presets/{id}", app.handleDeletePreset)
	mux.HandleFunc("GET /api/settings", app.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", app.handlePutSettings)
	mux.HandleFunc("GET /api/events", app.handleEvents)

	sub, err := fs.Sub(distFS, "web/dist")
	if err != nil {
		log.Fatalf("embed: %v", err)
	}
	fileServer := http.FileServer(http.FS(sub))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeErr(w, 404, "not found")
			return
		}
		// SPA fallback: unknown paths serve index.html
		if _, err := fs.Stat(sub, strings.TrimPrefix(r.URL.Path, "/")); err != nil {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	log.Printf("sdui listening on %s  (sd.cpp at %s, data=%s)", cfg.Addr, cfg.SdcppBaseURL, cfg.DataDir)
	log.Fatal(http.ListenAndServe(cfg.Addr, mux))
}
