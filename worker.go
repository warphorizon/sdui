package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func randomSeed() int64 {
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return time.Now().UnixNano() % (1 << 62)
	}
	return n.Int64()
}

func (a *App) findVariant(recipeID string) *Variant {
	cat := a.getCatalog(false)
	for _, fam := range cat.Families {
		for i := range fam.Variants {
			if fam.Variants[i].Recipe == recipeID {
				return &fam.Variants[i]
			}
		}
	}
	return nil
}

// buildPayload translates a UI job snapshot into the sd.cpp native img_gen body.
func (a *App) buildPayload(j *Job) map[string]any {
	p := j.Params
	seed := p.Seed
	if seed == -1 {
		seed = randomSeed()
	}
	sp := map[string]any{
		"scheduler":    p.Scheduler,
		"sample_method": p.Sampler,
		"sample_steps": p.Steps,
		"guidance":     map[string]any{"txt_cfg": p.CFG},
	}
	// flow_shift: MOSS recipes declare a default (5); only send when the variant has the feature.
	if v := a.findVariant(p.Recipe); v != nil && v.FlowShift && v.Defaults.FlowShift != nil {
		sp["flow_shift"] = *v.Defaults.FlowShift
	}
	payload := map[string]any{
		"prompt":              p.Prompt,
		"negative_prompt":     p.NegativePrompt,
		"width":               p.Width,
		"height":              p.Height,
		"seed":                seed,
		"batch_count":         1,
		"embed_image_metadata": false, // we embed richer A1111/Civitai metadata ourselves
		"preview":             "proj",
		"preview_interval":    2,
		"output_format":       "png",
		"sample_params":       sp,
		"lora":                []any{},
	}
	if p.ClipSkip > 1 {
		payload["clip_skip"] = p.ClipSkip
	}
	if p.Recipe != "" {
		models := map[string]string{}
		for slot, f := range p.Components {
			if strings.TrimSpace(f) != "" {
				models[slot] = f
			}
		}
		payload["model"] = map[string]any{"recipe": p.Recipe, "models": models}
	}
	if len(p.Loras) > 0 {
		lora := make([]any, 0, len(p.Loras))
		for _, l := range p.Loras {
			lora = append(lora, map[string]any{"path": l.Path, "multiplier": l.Multiplier, "is_high_noise": false})
		}
		payload["lora"] = lora
	}
	return payload
}

// --- queue worker ---------------------------------------------------------

func (a *App) workerLoop() {
	for {
		j := a.store.NextQueued()
		if j == nil {
			time.Sleep(350 * time.Millisecond)
			continue
		}
		a.runJob(j)
	}
}

func (a *App) runJob(j *Job) {
	payload := a.buildPayload(j)
	seed, _ := payload["seed"].(int64)
	now := time.Now()
	a.store.MutateJob(j.ID, func(jb *Job) {
		jb.Status = StatusRunning
		jb.Stage = "submitting"
		jb.ResolvedSeed = seed
		jb.StartedAt = &now
	})
	a.broadcastJob(j.ID)

	sdID, err := a.client.SubmitImgGen(payload)
	if err != nil {
		a.finishJob(j.ID, StatusFailed, "submitting", err.Error())
		return
	}
	a.store.MutateJob(j.ID, func(jb *Job) { jb.SDCPJobIDSet(sdID) })

	for {
		sj, perr := a.client.PollJob(sdID)
		if perr != nil {
			// keep polling; surface unreachability in the light payload
			cur := a.store.JobByID(j.ID)
			if cur != nil && !cur.ServerUnreach {
				a.store.MutateJob(j.ID, func(jb *Job) { jb.ServerUnreach = true })
				a.broadcastJob(j.ID)
			}
			if cur != nil && cur.CancelRequested {
				_ = a.client.CancelJob(sdID)
				a.finishJob(j.ID, StatusCancelled, "", "cancelled by user")
				return
			}
			time.Sleep(900 * time.Millisecond)
			continue
		}
		// mirror server state into our job
		a.store.MutateJob(j.ID, func(jb *Job) {
			jb.ServerUnreach = false
			jb.Stage = sj.Progress.Stage
			jb.Detail = sj.Progress.Detail
			jb.ProgressDone = sj.Progress.Completed
			jb.ProgressTotal = sj.Progress.Total
			if sj.Preview != nil && sj.Preview.B64JSON != "" {
				jb.PreviewStep = sj.Preview.Step
				jb.PreviewTotal = sj.Preview.TotalSteps
				jb.setPreview(sj.Preview.B64JSON) // same lock flavor; safe under store lock too
			}
		})
		a.broadcastJob(j.ID)

		switch sj.Status {
		case "completed":
			if sj.Result == nil || len(sj.Result.Images) == 0 {
				a.finishJob(j.ID, StatusFailed, "", "sd.cpp completed without images")
				return
			}
			if err := a.ingestResult(j, sj.Result.Images[0].B64JSON); err != nil {
				a.finishJob(j.ID, StatusFailed, "", err.Error())
				return
			}
			a.finishJob(j.ID, StatusCompleted, "", "")
			return
		case "failed":
			msg := "generation failed"
			if sj.Error != nil && sj.Error.Message != "" {
				msg = sj.Error.Message
			}
			a.finishJob(j.ID, StatusFailed, "", msg)
			return
		case "cancelled":
			a.finishJob(j.ID, StatusCancelled, "", "cancelled")
			return
		}
		time.Sleep(650 * time.Millisecond)
	}
}

func (j *Job) SDCPJobIDSet(id string) { j.SDCPPJobID = id }

func (a *App) finishJob(id, status, stage, errMsg string) {
	now := time.Now()
	a.store.MutateJob(id, func(jb *Job) {
		jb.Status = status
		if stage != "" {
			jb.Stage = stage
		}
		if errMsg != "" {
			jb.Error = errMsg
		}
		jb.ServerUnreach = false
		jb.CompletedAt = &now
		jb.setPreview("")
	})
	a.broadcastJob(id)
}

// ingestResult decodes the PNG, resolves hashes, embeds metadata, writes the file.
func (a *App) ingestResult(j *Job, b64 string) error {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return fmt.Errorf("cannot decode result image: %v", err)
	}
	p := j.Params
	cat := a.getCatalog(false)
	fileByID := map[string]ModelFile{}
	for _, f := range cat.Files {
		fileByID[f.ID] = f
	}
	hashOfFileID := func(fileID string) string {
		if f, ok := fileByID[fileID]; ok {
			return a.sha256File(a.resolveModelFile(f))
		}
		// unknown to current catalog: try resolving by the id alone
		return a.sha256File(a.resolveModelFile(ModelFile{ID: fileID, RelativePath: fileID, Path: fileID, Name: fileID}))
	}
	// primary model file (checkpoint or diffusion model)
	primarySlot := ""
	for _, slot := range []string{"model", "diffusion_model"} {
		if p.Components[slot] != "" {
			primarySlot = slot
			break
		}
	}
	modelName, modelHash := "", ""
	if primarySlot != "" {
		fid := p.Components[primarySlot]
		modelHash = hashOfFileID(fid)
		if f, ok := fileByID[fid]; ok && f.Name != "" {
			modelName = stemOf(f.Name)
		} else {
			modelName = stemOf(fid)
		}
	}
	// component hashes for the sdui chunk
	components := map[string]map[string]string{}
	for slot, fid := range p.Components {
		if fid == "" {
			continue
		}
		components[slot] = map[string]string{"file": fid, "sha256": hashOfFileID(fid)}
	}
	// lora hashes (infotext + sdui chunk)
	loraHashes := []LoraHash{}
	loraJSON := []map[string]any{}
	for _, l := range p.Loras {
		abs := a.resolveLoraFile(l.Path)
		h := a.sha256File(abs)
		name := l.Name
		if name == "" {
			name = stemOf(l.Path)
		}
		loraHashes = append(loraHashes, LoraHash{Name: name, Hash: h})
		loraJSON = append(loraJSON, map[string]any{"name": name, "path": l.Path, "weight": l.Multiplier, "sha256": h})
	}
	inf := InfotextInput{Params: p, Seed: j.ResolvedSeed, ModelName: modelName, ModelHash: modelHash, LoraHashes: loraHashes}
	infotext := BuildInfotext(inf)
	sduiJSON := BuildSduiJSON(inf, components, loraJSON)
	embedded, err := stripAndEmbedPNG(raw, infotext, sduiJSON)
	if err != nil {
		return fmt.Errorf("cannot embed metadata: %v", err)
	}
	w, h := pngDims(embedded)
	fname := fmt.Sprintf("sdui_%s_%s.png", time.Now().UTC().Format("20060102-150405"), j.ID[len(j.ID)-6:])
	fpath := filepath.Join(a.cfg.outputsDir(), fname)
	if err := os.WriteFile(fpath, embedded, 0o644); err != nil {
		return fmt.Errorf("cannot save image: %v", err)
	}
	a.store.MutateJob(j.ID, func(jb *Job) {
		jb.ImageFile = fname
		jb.ImageWidth, jb.ImageHeight = w, h
		jb.ModelName = modelName
		jb.Parameters = infotext
	})
	_ = makeThumb(fpath, filepath.Join(a.cfg.thumbsDir(), "t_"+fname[:len(fname)-4]+".jpg"), 384)
	return nil
}

func pngDims(b []byte) (int, int) {
	chunks, err := parsePNG(b)
	if err != nil {
		return 0, 0
	}
	for _, c := range chunks {
		if c.typ == "IHDR" && len(c.data) >= 8 {
			return int(binary.BigEndian.Uint32(c.data[0:4])), int(binary.BigEndian.Uint32(c.data[4:8]))
		}
	}
	return 0, 0
}

// --- startup import of orphan output PNGs --------------------------------

func (a *App) importOrphanOutputs() {
	entries, err := os.ReadDir(a.cfg.outputsDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(name), ".png") {
			continue
		}
		if a.store.HasImageFile(name) {
			continue
		}
		full := filepath.Join(a.cfg.outputsDir(), name)
		b, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		texts := ReadTextChunks(b)
		parsed := ParseInfotext(texts["parameters"])
		var sdui struct {
			Family  string `json:"family"`
			Variant string `json:"variant"`
			Model   struct {
				Name   string `json:"name"`
				SHA256 string `json:"sha256"`
			} `json:"model"`
			Components map[string]struct {
				File   string `json:"file"`
				SHA256 string `json:"sha256"`
			} `json:"components"`
			Loras []struct {
				Name   string  `json:"name"`
				Path   string  `json:"path"`
				Weight float64 `json:"weight"`
			} `json:"loras"`
		}
		_ = json.Unmarshal([]byte(texts["sdui"]), &sdui)
		params := JobParams{
			Prompt: parsed.Prompt, NegativePrompt: parsed.NegativePrompt,
			Family: sdui.Family, Recipe: sdui.Variant,
			Width: parsed.Width, Height: parsed.Height,
			Sampler: parsed.Sampler, Scheduler: parsed.Scheduler,
			Steps: parsed.Steps, CFG: parsed.CFG, Seed: parsed.Seed,
			ClipSkip: parsed.ClipSkip,
			Components: map[string]string{},
		}
		for slot, c := range sdui.Components {
			params.Components[slot] = c.File
		}
		for _, l := range sdui.Loras {
			params.Loras = append(params.Loras, LoraRef{Path: l.Path, Name: l.Name, Multiplier: l.Weight})
		}
		created := time.Now()
		if st, err := e.Info(); err == nil {
			created = st.ModTime()
		}
		w, h := pngDims(b)
		j := &Job{
			ID: newID("job"), Status: StatusCompleted, CreatedAt: created,
			Params: params, ResolvedSeed: parsed.Seed,
			ImageFile: name, ImageWidth: w, ImageHeight: h,
			ModelName: firstNonEmpty(sdui.Model.Name, parsed.ModelName),
			Parameters: texts["parameters"],
		}
		ct := created
		j.CompletedAt = &ct
		a.store.AddJob(j)
	}
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
