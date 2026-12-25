package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ---- sd.cpp wire types --------------------------------------------------

type ModelFile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Category     string `json:"category"`
	Root         string `json:"root,omitempty"`
	RelativePath string `json:"relative_path"`
	Path         string `json:"path"`
}

type Slot struct {
	ID         string   `json:"id"`
	Label      string   `json:"label"`
	Required   bool     `json:"required"`
	Category   string   `json:"category,omitempty"`
	Categories []string `json:"categories,omitempty"`
}

type RecipeDefaults struct {
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	Steps     int     `json:"steps,omitempty"`
	CfgScale  float64 `json:"cfg_scale,omitempty"`
	Sampler   string  `json:"sampling_method,omitempty"`
	Scheduler string  `json:"scheduler,omitempty"`
	FlowShift *float64 `json:"flow_shift,omitempty"`
}

type Variant struct {
	Recipe       string         `json:"recipe"` // internal id; frontend treats it as opaque and never displays the word for it
	Name         string         `json:"name"`
	Description  string         `json:"description,omitempty"`
	SizeMultiple int            `json:"size_multiple,omitempty"`
	Slots        []Slot         `json:"slots"`
	RequiredAny  [][]string     `json:"required_any,omitempty"`
	Defaults     RecipeDefaults `json:"defaults,omitempty"`
	Models       map[string]string `json:"models,omitempty"` // server-side per-slot default file ids, if any
	ClipSkip     bool           `json:"clip_skip,omitempty"`
	FlowShift    bool           `json:"flow_shift_feature,omitempty"`
	Lora         bool           `json:"lora_feature,omitempty"`
}

type Family struct {
	ID       string    `json:"id"` // "sdxl" | "moss"
	Label    string    `json:"label"`
	Variants []Variant `json:"variants"`
}

type LoraEntry struct {
	Path        string `json:"path"` // send verbatim in img_gen lora[]
	Name        string `json:"name"`
	DisplayPath string `json:"display_path,omitempty"`
}

type CurrentModel struct {
	State  string            `json:"state,omitempty"`
	Recipe string            `json:"recipe,omitempty"`
	Models map[string]string `json:"models,omitempty"`
}

type Catalog struct {
	Reachable  bool              `json:"reachable"`
	BaseURL    string            `json:"base_url"`
	Error      string            `json:"error,omitempty"`
	Families   []Family          `json:"families"`
	Files      []ModelFile       `json:"files"`
	Loras      []LoraEntry       `json:"loras"`
	Samplers   []string          `json:"samplers"`
	Schedulers []string          `json:"schedulers"`
	Current    *CurrentModel     `json:"current,omitempty"`
	PreviewOK  bool              `json:"preview_ok"`
	Limits     map[string]any    `json:"limits,omitempty"`
}

type sdSubmitResp struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	PollURL  string `json:"poll_url"`
}

type sdJob struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Status   string `json:"status"`
	Progress struct {
		Stage     string `json:"stage"`
		Detail    string `json:"detail"`
		Pass      int    `json:"pass"`
		Completed *int   `json:"completed"`
		Total     *int   `json:"total"`
		Unit      *string `json:"unit"`
	} `json:"progress"`
	Preview *struct {
		Pass       int    `json:"pass"`
		Step       int    `json:"step"`
		TotalSteps int    `json:"total_steps"`
		B64JSON    string `json:"b64_json"`
	} `json:"preview,omitempty"`
	Result *struct {
		OutputFormat string `json:"output_format"`
		Images       []struct {
			Index   int    `json:"index"`
			B64JSON string `json:"b64_json"`
		} `json:"images"`
	} `json:"result,omitempty"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

type SDClient struct {
	base string
	key  string
	http *http.Client
}

func NewSDClient(base, key string) *SDClient {
	return &SDClient{base: strings.TrimRight(base, "/"), key: key, http: &http.Client{Timeout: 120 * time.Second}}
}

func (c *SDClient) do(method, path string, body any, timeout time.Duration) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	client := c.http
	if timeout > 0 {
		client = &http.Client{Timeout: timeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

// serverErr extracts a human message from an sd-server error body.
func serverErr(status int, body []byte) string {
	var v struct {
		Error   any    `json:"error"`
		Message string `json:"message"`
		Code    string `json:"code"`
	}
	if json.Unmarshal(body, &v) == nil {
		switch e := v.Error.(type) {
		case string:
			if e != "" {
				return fmt.Sprintf("sd.cpp HTTP %d: %s", status, e)
			}
		case map[string]any:
			if m, ok := e["message"].(string); ok && m != "" {
				return fmt.Sprintf("sd.cpp HTTP %d: %s", status, m)
			}
		}
		if v.Message != "" {
			return fmt.Sprintf("sd.cpp HTTP %d: %s", status, v.Message)
		}
	}
	s := strings.TrimSpace(string(body))
	if len(s) > 300 {
		s = s[:300]
	}
	if s == "" {
		return fmt.Sprintf("sd.cpp HTTP %d", status)
	}
	return fmt.Sprintf("sd.cpp HTTP %d: %s", status, s)
}

type rawRecipe struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Description   string         `json:"description"`
	SizeMultiple  int            `json:"size_multiple"`
	Slots         []Slot         `json:"slots"`
	RequiredAny   [][]string     `json:"required_any"`
	Defaults      RecipeDefaults `json:"defaults"`
	Models        map[string]string `json:"models"`
	Features      map[string]bool `json:"effective_features"`
}

// familyForRecipe maps an sd.cpp recipe to one of our two families, or "" to hide it.
// SDXL controlnet/inpainting variants are intentionally excluded (txt2img checkpoints only).
func familyForRecipe(id, name string) string {
	lid := strings.ToLower(id)
	lname := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lid, "moss") || strings.Contains(lname, "moss"):
		return "moss"
	case lid == "sdxl" || strings.HasPrefix(lid, "sdxl-"):
		if strings.Contains(lid, "controlnet") || strings.Contains(lid, "inpaint") {
			return ""
		}
		return "sdxl"
	}
	return ""
}

func (c *SDClient) refreshCatalog() error {
	_, _, err := c.do("POST", "/sdcpp/v1/models/refresh", map[string]any{}, 60*time.Second)
	return err
}

// FetchCatalog talks to recipes/model-files/capabilities/models-status and
// returns the sanitized catalog. On any failure Reachable=false with Error set.
func (c *SDClient) FetchCatalog(refresh bool) Catalog {
	cat := Catalog{BaseURL: c.base, Families: []Family{
		{ID: "sdxl", Label: "SDXL"}, {ID: "moss", Label: "MOSS-Image"},
	}}
	if refresh {
		_ = c.refreshCatalog()
	}
	// capabilities first: cheap reachability probe + samplers/schedulers/loras.
	code, body, err := c.do("GET", "/sdcpp/v1/capabilities", nil, 10*time.Second)
	if err != nil {
		cat.Error = "cannot reach sd.cpp server at " + c.base + ": " + err.Error()
		return cat
	}
	if code != 200 {
		cat.Error = serverErr(code, body)
		return cat
	}
	var caps struct {
		Samplers    []string       `json:"samplers"`
		Schedulers  []string       `json:"schedulers"`
		Loras       []LoraEntry    `json:"loras"`
		PreviewModes []string      `json:"preview_modes"`
		Limits      map[string]any `json:"limits"`
	}
	_ = json.Unmarshal(body, &caps)
	cat.Samplers = caps.Samplers
	cat.Schedulers = caps.Schedulers
	cat.Loras = caps.Loras
	cat.Limits = caps.Limits
	for _, m := range caps.PreviewModes {
		if m == "proj" {
			cat.PreviewOK = true
		}
	}

	// model files
	code, body, err = c.do("GET", "/sdcpp/v1/model-files", nil, 15*time.Second)
	if err == nil && code == 200 {
		var mf struct {
			Files []ModelFile `json:"files"`
		}
		_ = json.Unmarshal(body, &mf)
		cat.Files = mf.Files
	}
	// recipes → families
	code, body, err = c.do("GET", "/sdcpp/v1/recipes", nil, 15*time.Second)
	if err == nil && code == 200 {
		var rr struct {
			Recipes []rawRecipe `json:"recipes"`
		}
		_ = json.Unmarshal(body, &rr)
		byFamily := map[string][]Variant{}
		for _, r := range rr.Recipes {
			fam := familyForRecipe(r.ID, r.Name)
			if fam == "" {
				continue
			}
			v := Variant{
				Recipe: r.ID, Name: r.Name, Description: r.Description,
				SizeMultiple: r.SizeMultiple, Slots: r.Slots, RequiredAny: r.RequiredAny,
				Defaults: r.Defaults, Models: r.Models,
			}
			if v.SizeMultiple == 0 {
				v.SizeMultiple = 8
			}
			if r.Features != nil {
				v.ClipSkip = r.Features["clip_skip"]
				v.FlowShift = r.Features["flow_shift"]
				v.Lora = r.Features["lora"]
			}
			byFamily[fam] = append(byFamily[fam], v)
		}
		for i := range cat.Families {
			cat.Families[i].Variants = byFamily[cat.Families[i].ID]
		}
	}
	// current model status (best effort)
	if code2, body2, err2 := c.do("GET", "/sdcpp/v1/models/status", nil, 10*time.Second); err2 == nil && code2 == 200 {
		var st struct {
			State  string            `json:"state"`
			Recipe any               `json:"recipe"`
			Models map[string]string `json:"models"`
		}
		if json.Unmarshal(body2, &st) == nil {
			cm := &CurrentModel{State: st.State, Models: st.Models}
			if s, ok := st.Recipe.(string); ok {
				cm.Recipe = s
			} else if m, ok := st.Recipe.(map[string]any); ok {
				if id, ok := m["id"].(string); ok {
					cm.Recipe = id
				}
			}
			cat.Current = cm
		}
	}
	// fallback loras from model-files when capabilities list is empty
	if len(cat.Loras) == 0 {
		for _, f := range cat.Files {
			if f.Category == "loras" {
				cat.Loras = append(cat.Loras, LoraEntry{Path: f.ID, Name: f.Name, DisplayPath: f.RelativePath})
			}
		}
	}
	cat.Reachable = true
	return cat
}

// SubmitImgGen submits one native async image job and returns the sd.cpp job id.
func (c *SDClient) SubmitImgGen(payload map[string]any) (string, error) {
	code, body, err := c.do("POST", "/sdcpp/v1/img_gen", payload, 60*time.Second)
	if err != nil {
		return "", fmt.Errorf("cannot reach sd.cpp server at %s: %v", c.base, err)
	}
	if code != 202 && code != 200 {
		return "", fmt.Errorf("%s", serverErr(code, body))
	}
	var resp sdSubmitResp
	if json.Unmarshal(body, &resp) != nil || resp.ID == "" {
		return "", fmt.Errorf("sd.cpp returned an unreadable submission response (HTTP %d)", code)
	}
	return resp.ID, nil
}

func (c *SDClient) PollJob(id string) (*sdJob, error) {
	code, body, err := c.do("GET", "/sdcpp/v1/jobs/"+id, nil, 20*time.Second)
	if err != nil {
		return nil, err
	}
	if code == 404 || code == 410 {
		return nil, fmt.Errorf("sd.cpp job %s is gone (HTTP %d)", id, code)
	}
	if code != 200 {
		return nil, fmt.Errorf("%s", serverErr(code, body))
	}
	var j sdJob
	if err := json.Unmarshal(body, &j); err != nil {
		return nil, fmt.Errorf("unreadable sd.cpp job response: %v", err)
	}
	return &j, nil
}

func (c *SDClient) CancelJob(id string) error {
	code, body, err := c.do("POST", "/sdcpp/v1/jobs/"+id+"/cancel", nil, 20*time.Second)
	if err != nil {
		return err
	}
	if code != 200 && code != 202 {
		return fmt.Errorf("%s", serverErr(code, body))
	}
	return nil
}
