package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// resolveModelFile finds a model file on the local disk for hashing.
// Preference order (see AGENTS.md):
//  1. sdcpp_cwd + the server-provided `path` (relative to sd-server's cwd)
//  2. the path as-is (absolute, or relative to our cwd)
//  3. each configured model_dir + `relative_path`
//  4. sdcpp_cwd/models + relative_path
func (a *App) resolveModelFile(f ModelFile) string {
	candidates := []string{}
	add := func(p string) {
		if p != "" {
			candidates = append(candidates, p)
		}
	}
	if f.Path != "" {
		if !filepath.IsAbs(f.Path) && a.cfg.SdcppCwd != "" {
			add(filepath.Join(a.cfg.SdcppCwd, f.Path))
		}
		add(f.Path)
	}
	for _, d := range a.cfg.ModelDirs {
		if f.RelativePath != "" {
			add(filepath.Join(d, f.RelativePath))
		}
	}
	if f.RelativePath != "" && a.cfg.SdcppCwd != "" {
		add(filepath.Join(a.cfg.SdcppCwd, "models", f.RelativePath))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			abs, err := filepath.Abs(c)
			if err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

// resolveLoraFile is the same search for a capabilities LoRA path (often a bare filename).
func (a *App) resolveLoraFile(path string) string {
	candidates := []string{}
	add := func(p string) {
		if p != "" {
			candidates = append(candidates, p)
		}
	}
	add(path)
	if !filepath.IsAbs(path) {
		rel := "loras/" + path
		if a.cfg.SdcppCwd != "" {
			add(filepath.Join(a.cfg.SdcppCwd, "models", filepath.FromSlash(rel)))
		}
		for _, d := range a.cfg.ModelDirs {
			add(filepath.Join(d, filepath.FromSlash(rel)))
			add(filepath.Join(d, filepath.FromSlash(path)))
		}
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			abs, err := filepath.Abs(c)
			if err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

// sha256File returns the full SHA256 hex of a file, cached by path+size+mtime.
// Returns "" when the file is not readable locally.
func (a *App) sha256File(abs string) string {
	if abs == "" {
		return ""
	}
	st, err := os.Stat(abs)
	if err != nil {
		return ""
	}
	if e, ok := a.store.HashGet(abs); ok && e.Size == st.Size() && e.Mtime == st.ModTime().Unix() && e.SHA256 != "" {
		return e.SHA256
	}
	f, err := os.Open(abs)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	sum := hex.EncodeToString(h.Sum(nil))
	a.store.HashPut(abs, HashEntry{Size: st.Size(), Mtime: st.ModTime().Unix(), SHA256: sum})
	return sum
}

func shortHash(full string) string {
	if len(full) > 10 {
		return full[:10]
	}
	return full
}

// stemOf returns a display model name from a file id/path: basename without extension.
func stemOf(p string) string {
	p = filepath.FromSlash(p)
	base := filepath.Base(p)
	if ext := filepath.Ext(base); ext != "" {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}
