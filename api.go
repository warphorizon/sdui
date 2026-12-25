package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- SSE hub ------------------------------------------------------------

type Hub struct {
	mu   sync.Mutex
	subs map[chan []byte]bool
}

func newHub() *Hub { return &Hub{subs: map[chan []byte]bool{}} }

func (h *Hub) subscribe() chan []byte {
	ch := make(chan []byte, 32)
	h.mu.Lock()
	h.subs[ch] = true
	h.mu.Unlock()
	return ch
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

func (h *Hub) broadcast(b []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- b:
		default: // slow client: drop, frontend refetches on reconnect/poll
		}
	}
}

func (a *App) broadcastJob(id string) {
	j := a.store.JobByID(id)
	if j == nil {
		return
	}
	b, err := json.Marshal(map[string]any{"type": "job", "job": j.Light(true)})
	if err == nil {
		a.hub.broadcast(b)
	}
}

// ---- helpers ------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func decodeBody(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("invalid request body: %v", err)
	}
	return nil
}

func atoiDefault(s string, d int) int {
	if s == "" {
		return d
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return d
}

func (a *App) removeImageFiles(j *Job) {
	if j == nil || j.ImageFile == "" {
		return
	}
	_ = os.Remove(filepath.Join(a.cfg.outputsDir(), j.ImageFile))
	_ = os.Remove(a.thumbPath(j.ImageFile))
}

func (a *App) thumbPath(imageFile string) string {
	return filepath.Join(a.cfg.thumbsDir(), "t_"+strings.TrimSuffix(imageFile, filepath.Ext(imageFile))+".jpg")
}

// ---- validation ---------------------------------------------------------

func validateParams(p JobParams) error {
	if strings.TrimSpace(p.Prompt) == "" {
		return errors.New("prompt is required")
	}
	if p.Width < 64 || p.Width > 4096 || p.Height < 64 || p.Height > 4096 {
		return errors.New("width and height must be between 64 and 4096")
	}
	if p.Steps < 1 || p.Steps > 200 {
		return errors.New("steps must be between 1 and 200")
	}
	if p.CFG < 0 || p.CFG > 30 {
		return errors.New("cfg scale must be between 0 and 30")
	}
	for _, l := range p.Loras {
		if l.Path == "" {
			return errors.New("each lora needs a path")
		}
		if l.Multiplier < -5 || l.Multiplier > 5 {
			return errors.New("lora multiplier must be between -5 and 5")
		}
	}
	// required component slots per family (backend mirror of the recipe rules)
	has := func(slot string) bool { return p.Components != nil && strings.TrimSpace(p.Components[slot]) != "" }
	if p.Recipe != "" {
		switch {
		case strings.HasPrefix(p.Recipe, "moss"):
			if !has("diffusion_model") || !has("llm") || !has("tokenizer") {
				return errors.New("MOSS-Image needs a diffusion model, text encoder and tokenizer selected (Model tab)")
			}
			if !has("vae") && !has("tae") {
				return errors.New("MOSS-Image needs a VAE or TAE selected (Model tab)")
			}
		case strings.HasPrefix(p.Recipe, "sdxl"):
			if !has("model") {
				return errors.New("SDXL needs a checkpoint selected (Model tab)")
			}
		}
	}
	return nil
}

// ---- handlers -----------------------------------------------------------

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	cat := a.getCatalog(false)
	writeJSON(w, 200, map[string]any{
		"ok": true, "sdcpp_reachable": cat.Reachable, "sdcpp_base_url": a.cfg.SdcppBaseURL,
		"started_at": a.startedAt.Format(time.RFC3339),
	})
}

func (a *App) handleCatalog(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "1"
	writeJSON(w, 200, a.getCatalog(refresh))
}

func (a *App) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	var p JobParams
	if err := decodeBody(r, &p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	// snap dimensions to a multiple of 8 (server recipes want 16/64; frontend aligns precisely)
	p.Width = snapInit(p.Width, 8)
	p.Height = snapInit(p.Height, 8)
	if err := validateParams(p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	j := &Job{
		ID:        newID("job"),
		Status:    StatusQueued,
		CreatedAt: time.Now(),
		Params:    p,
	}
	a.store.AddJob(j)
	a.broadcastJob(j.ID)
	writeJSON(w, 201, j.Light(false))
}

func snapInit(v, m int) int {
	if m <= 1 || v <= 0 {
		return v
	}
	r := v % m
	if r == 0 {
		return v
	}
	down := v - r
	if down < 64 {
		return v + (m - r)
	}
	return down
}

func (a *App) handleListJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := atoiDefault(q.Get("limit"), 100)
	offset := atoiDefault(q.Get("offset"), 0)
	status := q.Get("status")
	jobs := a.store.JobsNewestFirst()
	out := []LightJob{}
	seen := 0
	for _, j := range jobs {
		if status != "" && j.Status != status {
			continue
		}
		if seen >= offset && len(out) < limit {
			out = append(out, j.Light(j.Status == StatusRunning))
		}
		seen++
	}
	writeJSON(w, 200, map[string]any{"jobs": out, "total": seen})
}

func (a *App) handleGetJob(w http.ResponseWriter, r *http.Request) {
	j := a.store.JobByID(r.PathValue("id"))
	if j == nil {
		writeErr(w, 404, "job not found")
		return
	}
	writeJSON(w, 200, j.Light(true))
}

func (a *App) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	j := a.store.JobByID(id)
	if j == nil {
		writeErr(w, 404, "job not found")
		return
	}
	switch j.Status {
	case StatusQueued:
		a.store.MutateJob(id, func(jb *Job) { jb.Status = StatusCancelled; jb.CancelRequested = true })
		a.broadcastJob(id)
		writeJSON(w, 200, a.store.JobByID(id).Light(false))
	case StatusRunning:
		a.store.MutateJob(id, func(jb *Job) { jb.CancelRequested = true })
		if j.SDCPPJobID != "" {
			if err := a.client.CancelJob(j.SDCPPJobID); err != nil {
				writeErr(w, 502, err.Error())
				return
			}
		}
		a.broadcastJob(id)
		writeJSON(w, 200, a.store.JobByID(id).Light(true))
	default:
		writeJSON(w, 200, j.Light(false))
	}
}

func (a *App) handleRetryJob(w http.ResponseWriter, r *http.Request) {
	old := a.store.JobByID(r.PathValue("id"))
	if old == nil {
		writeErr(w, 404, "job not found")
		return
	}
	p := old.Params
	// a resolved random seed becomes the explicit seed of the retry
	if p.Seed == -1 && old.ResolvedSeed != 0 {
		p.Seed = old.ResolvedSeed
	}
	j := &Job{ID: newID("job"), Status: StatusQueued, CreatedAt: time.Now(), Params: p}
	a.store.AddJob(j)
	a.broadcastJob(j.ID)
	writeJSON(w, 201, j.Light(false))
}

func (a *App) handleDeleteJob(w http.ResponseWriter, r *http.Request) {
	j := a.store.JobByID(r.PathValue("id"))
	if j == nil {
		writeErr(w, 404, "job not found")
		return
	}
	if j.Status == StatusQueued || j.Status == StatusRunning {
		writeErr(w, 409, "cancel the job before deleting it")
		return
	}
	a.removeImageFiles(j)
	a.store.DeleteJob(j.ID)
	a.hub.broadcast([]byte(`{"type":"job_deleted","id":"` + j.ID + `"}`))
	writeJSON(w, 200, map[string]any{"ok": true})
}

// imageView is the gallery/lightbox/detail shape.
func (a *App) imageView(j *Job) map[string]any {
	parsed := ParseInfotext(j.Parameters)
	return map[string]any{
		"id": j.ID, "created_at": j.CreatedAt, "completed_at": j.CompletedAt,
		"image_file": j.ImageFile, "width": firstPos(j.ImageWidth, j.Params.Width),
		"height": firstPos(j.ImageHeight, j.Params.Height),
		"url": "/api/images/" + j.ID + "/file", "thumb_url": "/api/images/" + j.ID + "/thumb",
		"params": j.Params, "resolved_seed": j.ResolvedSeed, "model_name": j.ModelName,
		"parameters": j.Parameters, "parsed": parsed,
	}
}

func firstPos(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}

func (a *App) handleListImages(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := atoiDefault(q.Get("limit"), 200)
	offset := atoiDefault(q.Get("offset"), 0)
	out := []map[string]any{}
	seen := 0
	for _, j := range a.store.JobsNewestFirst() {
		if j.Status != StatusCompleted || j.ImageFile == "" {
			continue
		}
		if seen >= offset && len(out) < limit {
			out = append(out, a.imageView(j))
		}
		seen++
	}
	writeJSON(w, 200, map[string]any{"images": out, "total": seen})
}

func (a *App) handleGetImage(w http.ResponseWriter, r *http.Request) {
	j := a.store.JobByID(r.PathValue("id"))
	if j == nil || j.ImageFile == "" {
		writeErr(w, 404, "image not found")
		return
	}
	writeJSON(w, 200, a.imageView(j))
}

// setFileDisposition names the served file after its real on-disk name so a
// browser "save image as" keeps it (inline by default; attachment with ?download=1).
func setFileDisposition(w http.ResponseWriter, filename string, attachment bool) {
	name := strings.ReplaceAll(filepath.Base(filename), `"`, "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	kind := "inline"
	if attachment {
		kind = "attachment"
	}
	w.Header().Set("Content-Disposition", kind+"; filename=\""+name+"\"")
}

func (a *App) handleImageFile(w http.ResponseWriter, r *http.Request) {
	j := a.store.JobByID(r.PathValue("id"))
	if j == nil || j.ImageFile == "" {
		writeErr(w, 404, "image not found")
		return
	}
	p := filepath.Join(a.cfg.outputsDir(), j.ImageFile)
	setFileDisposition(w, j.ImageFile, r.URL.Query().Get("download") == "1")
	http.ServeFile(w, r, p)
}

func (a *App) handleImageThumb(w http.ResponseWriter, r *http.Request) {
	j := a.store.JobByID(r.PathValue("id"))
	if j == nil || j.ImageFile == "" {
		writeErr(w, 404, "image not found")
		return
	}
	src := filepath.Join(a.cfg.outputsDir(), j.ImageFile)
	dst := a.thumbPath(j.ImageFile)
	if err := makeThumb(src, dst, 384); err != nil {
		// fall back to the full file
		setFileDisposition(w, j.ImageFile, false)
		http.ServeFile(w, r, src)
		return
	}
	setFileDisposition(w, filepath.Base(dst), false)
	http.ServeFile(w, r, dst)
}

func (a *App) handleDeleteImage(w http.ResponseWriter, r *http.Request) {
	j := a.store.JobByID(r.PathValue("id"))
	if j == nil {
		writeErr(w, 404, "image not found")
		return
	}
	a.removeImageFiles(j)
	a.store.DeleteJob(j.ID)
	a.hub.broadcast([]byte(`{"type":"job_deleted","id":"` + j.ID + `"}`))
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---- presets ------------------------------------------------------------

func (a *App) handleListPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"presets": a.store.Presets()})
}

func (a *App) handleCreatePreset(w http.ResponseWriter, r *http.Request) {
	var p Preset
	if err := decodeBody(r, &p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(p.Name) == "" {
		writeErr(w, 400, "preset name is required")
		return
	}
	now := time.Now()
	p.ID = newID("preset")
	p.CreatedAt, p.UpdatedAt = now, now
	a.store.PutPreset(&p)
	writeJSON(w, 201, p)
}

func (a *App) handleUpdatePreset(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old := a.store.PresetByID(id)
	if old == nil {
		writeErr(w, 404, "preset not found")
		return
	}
	var p Preset
	if err := decodeBody(r, &p); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if strings.TrimSpace(p.Name) == "" {
		writeErr(w, 400, "preset name is required")
		return
	}
	p.ID = id
	p.CreatedAt = old.CreatedAt
	p.UpdatedAt = time.Now()
	a.store.PutPreset(&p)
	writeJSON(w, 200, p)
}

func (a *App) handleDeletePreset(w http.ResponseWriter, r *http.Request) {
	if !a.store.DeletePreset(r.PathValue("id")) {
		writeErr(w, 404, "preset not found")
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---- settings / events --------------------------------------------------

func (a *App) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(a.store.Settings())
}

func (a *App) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	body := make([]byte, 0, 4096)
	buf := make([]byte, 4096)
	for {
		n, err := r.Body.Read(buf)
		if n > 0 {
			body = append(body, buf[:n]...)
		}
		if err != nil {
			break
		}
	}
	if len(body) == 0 {
		writeErr(w, 400, "empty settings body")
		return
	}
	var probe map[string]any
	if err := json.Unmarshal(body, &probe); err != nil {
		writeErr(w, 400, "settings must be a JSON object")
		return
	}
	a.store.PutSettings(json.RawMessage(body))
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (a *App) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "streaming not supported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch := a.hub.subscribe()
	defer a.hub.unsubscribe(ch)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	_, _ = fmt.Fprintf(w, "event: ready\ndata: {}\n\n")
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			_, _ = fmt.Fprintf(w, "event: update\ndata: %s\n\n", b)
			fl.Flush()
		case <-ticker.C:
			_, _ = fmt.Fprintf(w, ": heartbeat\n\n")
			fl.Flush()
		}
	}
}
