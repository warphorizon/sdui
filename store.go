package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---- domain types -------------------------------------------------------

type LoraRef struct {
	Path       string  `json:"path"` // capabilities loras[].path, sent verbatim to sd.cpp
	Name       string  `json:"name,omitempty"`
	Multiplier float64 `json:"multiplier"`
}

type JobParams struct {
	Prompt         string            `json:"prompt"`
	NegativePrompt string            `json:"negative_prompt"`
	Family         string            `json:"family,omitempty"` // "sdxl" | "moss" | "" (server current)
	Recipe         string            `json:"recipe,omitempty"` // internal sd.cpp recipe id; "" = server current model
	Components     map[string]string `json:"components,omitempty"` // slot -> model-file id
	Loras          []LoraRef         `json:"loras,omitempty"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	Megapixels     float64           `json:"megapixels,omitempty"`
	Aspect         string            `json:"aspect,omitempty"` // e.g. "3:4"
	Sampler        string            `json:"sampler"`
	Scheduler      string            `json:"scheduler"`
	Steps          int               `json:"steps"`
	CFG            float64           `json:"cfg"`
	Seed           int64             `json:"seed"` // -1 = random (resolved at submit time)
	ClipSkip       int               `json:"clip_skip,omitempty"` // <=1 means unset
}

const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

type Job struct {
	ID               string    `json:"id"`
	SDCPPJobID       string    `json:"sdcpp_job_id,omitempty"`
	Status           string    `json:"status"`
	Stage            string    `json:"stage,omitempty"`
	Detail           string    `json:"detail,omitempty"`
	CancelRequested  bool      `json:"cancel_requested,omitempty"`
	ProgressDone     *int      `json:"progress_completed,omitempty"`
	ProgressTotal    *int      `json:"progress_total,omitempty"`
	PreviewStep      int       `json:"preview_step,omitempty"`
	PreviewTotal     int       `json:"preview_total_steps,omitempty"`
	ServerUnreach    bool      `json:"server_unreachable,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	StartedAt        *time.Time `json:"started_at,omitempty"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	Params           JobParams `json:"params"`
	ResolvedSeed     int64     `json:"resolved_seed,omitempty"`
	Error            string    `json:"error,omitempty"`
	ImageFile        string    `json:"image_file,omitempty"`
	ImageWidth       int       `json:"image_width,omitempty"`
	ImageHeight      int       `json:"image_height,omitempty"`
	ModelName        string    `json:"model_name,omitempty"`
	Parameters       string    `json:"parameters,omitempty"` // A1111 infotext embedded in the PNG

	mu         sync.Mutex
	previewB64 string // latest preview frame (b64, no data-url prefix); memory only
}

func (j *Job) setPreview(b64 string) { j.mu.Lock(); j.previewB64 = b64; j.mu.Unlock() }
func (j *Job) preview() string       { j.mu.Lock(); defer j.mu.Unlock(); return j.previewB64 }

// Light is the JSON view sent to the frontend (includes preview as a data URL when running).
type LightJob struct {
	*Job
	PreviewB64 string `json:"preview_b64,omitempty"`
}

func (j *Job) Light(includePreview bool) LightJob {
	lj := LightJob{Job: j}
	if includePreview && j.Status == StatusRunning {
		if p := j.preview(); p != "" {
			lj.PreviewB64 = previewDataURL(p)
		}
	}
	return lj
}

// previewDataURL wraps a raw sd.cpp preview frame, sniffing PNG vs JPEG magic bytes.
func previewDataURL(b64 string) string {
	mime := "image/png"
	if raw, err := base64.StdEncoding.DecodeString(b64); err == nil && len(raw) >= 2 {
		if raw[0] == 0xFF && raw[1] == 0xD8 {
			mime = "image/jpeg"
		}
	}
	return "data:" + mime + ";base64," + b64
}

type Preset struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Params    JobParams `json:"params"`
}

type HashEntry struct {
	Size    int64  `json:"size"`
	Mtime   int64  `json:"mtime"` // unix seconds
	SHA256  string `json:"sha256"`
}

// ---- store --------------------------------------------------------------

type Store struct {
	mu       sync.Mutex
	dir      string
	jobs     []*Job // creation order (oldest first)
	presets  []*Preset
	settings json.RawMessage
	hashes   map[string]HashEntry
}

func newID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s-%s", prefix, time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(b[:]))
}

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dir, "outputs"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "thumbs"), 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, hashes: map[string]HashEntry{}}
	_ = s.loadJSON("jobs.json", &s.jobs)
	_ = s.loadJSON("presets.json", &s.presets)
	_ = s.loadJSON("hashes.json", &s.hashes)
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		s.settings = b
	}
	// Jobs interrupted by a restart can never resume (their sd.cpp job ids are
	// meaningless now); surface them as failed with a Retry action.
	now := time.Now()
	changed := false
	for _, j := range s.jobs {
		if j.Status == StatusQueued || j.Status == StatusRunning {
			j.Status = StatusFailed
			j.Error = "interrupted by server restart — use Retry to run again"
			t := now
			j.CompletedAt = &t
			changed = true
		}
	}
	if changed {
		_ = s.saveJobsLocked()
	}
	return s, nil
}

func (s *Store) loadJSON(name string, v any) error {
	b, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *Store) saveJobsLocked() error {
	b, err := json.MarshalIndent(s.jobs, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "jobs.json"), b)
}
func (s *Store) savePresetsLocked() error {
	b, err := json.MarshalIndent(s.presets, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "presets.json"), b)
}
func (s *Store) saveHashesLocked() error {
	b, err := json.Marshal(s.hashes)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.dir, "hashes.json"), b)
}

// Save persists one record type. Callers hold no lock; order is by name.
func (s *Store) SaveJobs()    { s.mu.Lock(); defer s.mu.Unlock(); _ = s.saveJobsLocked() }
func (s *Store) SavePresets() { s.mu.Lock(); defer s.mu.Unlock(); _ = s.savePresetsLocked() }

// --- jobs (callers may hold onto *Job; always mutate under s.mu via Own)

func (s *Store) AddJob(j *Job) {
	s.mu.Lock()
	s.jobs = append(s.jobs, j)
	_ = s.saveJobsLocked()
	s.mu.Unlock()
}

func (s *Store) JobByID(id string) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.ID == id {
			return j
		}
	}
	return nil
}

// JobsNewestFirst returns a copy of the slice, newest first.
func (s *Store) JobsNewestFirst() []*Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Job, len(s.jobs))
	copy(out, s.jobs)
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt.After(out[b].CreatedAt) })
	return out
}

func (s *Store) NextQueued() *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs { // creation order = FIFO
		if j.Status == StatusQueued {
			return j
		}
	}
	return nil
}

func (s *Store) DeleteJob(id string) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, j := range s.jobs {
		if j.ID == id {
			s.jobs = append(s.jobs[:i], s.jobs[i+1:]...)
			_ = s.saveJobsLocked()
			return j
		}
	}
	return nil
}

// Mutate runs fn on a job under the store lock and persists jobs.
func (s *Store) MutateJob(id string, fn func(*Job)) *Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.ID == id {
			fn(j)
			_ = s.saveJobsLocked()
			return j
		}
	}
	return nil
}

func (s *Store) HasImageFile(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.ImageFile == name {
			return true
		}
	}
	return false
}

// --- presets

func (s *Store) Presets() []*Preset {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Preset, len(s.presets))
	copy(out, s.presets)
	sort.Slice(out, func(a, b int) bool { return strings.ToLower(out[a].Name) < strings.ToLower(out[b].Name) })
	return out
}

func (s *Store) PresetByID(id string) *Preset {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.presets {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *Store) PutPreset(p *Preset) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.presets {
		if old.ID == p.ID {
			s.presets[i] = p
			_ = s.savePresetsLocked()
			return
		}
	}
	s.presets = append(s.presets, p)
	_ = s.savePresetsLocked()
}

func (s *Store) DeletePreset(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.presets {
		if p.ID == id {
			s.presets = append(s.presets[:i], s.presets[i+1:]...)
			_ = s.savePresetsLocked()
			return true
		}
	}
	return false
}

// --- settings / hashes

func (s *Store) Settings() json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.settings) == 0 {
		return json.RawMessage(`{}`)
	}
	return append(json.RawMessage(nil), s.settings...)
}

func (s *Store) PutSettings(b json.RawMessage) {
	s.mu.Lock()
	s.settings = append(json.RawMessage(nil), b...)
	_ = writeAtomic(filepath.Join(s.dir, "settings.json"), b)
	s.mu.Unlock()
}

func (s *Store) HashGet(abs string) (HashEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.hashes[abs]
	return e, ok
}

func (s *Store) HashPut(abs string, e HashEntry) {
	s.mu.Lock()
	s.hashes[abs] = e
	_ = s.saveHashesLocked()
	s.mu.Unlock()
}
