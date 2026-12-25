package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"regexp"
	"strconv"
	"strings"
)

// ---- PNG text chunks ----------------------------------------------------

var pngSig = []byte{137, 80, 78, 71, 13, 10, 26, 10}

type pngChunk struct {
	typ  string
	data []byte
}

func parsePNG(b []byte) ([]pngChunk, error) {
	if len(b) < 8 || !bytes.Equal(b[:8], pngSig) {
		return nil, fmt.Errorf("not a PNG")
	}
	var out []pngChunk
	for pos := 8; pos+8 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[pos : pos+4]))
		if pos+12+n > len(b) {
			return nil, fmt.Errorf("truncated PNG chunk")
		}
		typ := string(b[pos+4 : pos+8])
		data := b[pos+8 : pos+8+n]
		out = append(out, pngChunk{typ, append([]byte(nil), data...)})
		pos += 12 + n
		if typ == "IEND" {
			break
		}
	}
	return out, nil
}

func writePNG(chunks []pngChunk) []byte {
	var buf bytes.Buffer
	buf.Write(pngSig)
	for _, c := range chunks {
		var lb [4]byte
		binary.BigEndian.PutUint32(lb[:], uint32(len(c.data)))
		buf.Write(lb[:])
		buf.WriteString(c.typ)
		buf.Write(c.data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(c.typ))
		_, _ = crc.Write(c.data)
		var cb [4]byte
		binary.BigEndian.PutUint32(cb[:], crc.Sum32())
		buf.Write(cb[:])
	}
	return buf.Bytes()
}

func textChunk(keyword, text string) pngChunk {
	return pngChunk{"tEXt", append(append([]byte(nil), keyword...), append([]byte{0}, text...)...)}
}

// stripAndEmbedPNG removes all existing text chunks and inserts ours right after IHDR.
func stripAndEmbedPNG(pngBytes []byte, parameters, sduiJSON string) ([]byte, error) {
	chunks, err := parsePNG(pngBytes)
	if err != nil {
		return nil, err
	}
	out := make([]pngChunk, 0, len(chunks)+2)
	inserted := false
	for _, c := range chunks {
		if c.typ == "tEXt" || c.typ == "iTXt" || c.typ == "zTXt" {
			continue
		}
		out = append(out, c)
		if c.typ == "IHDR" && !inserted {
			out = append(out, textChunk("parameters", parameters))
			if sduiJSON != "" {
				out = append(out, textChunk("sdui", sduiJSON))
			}
			inserted = true
		}
	}
	if !inserted {
		return nil, fmt.Errorf("PNG has no IHDR chunk")
	}
	return writePNG(out), nil
}

// ReadTextChunks returns decoded tEXt key/value pairs (first occurrence wins).
func ReadTextChunks(b []byte) map[string]string {
	out := map[string]string{}
	chunks, err := parsePNG(b)
	if err != nil {
		return out
	}
	for _, c := range chunks {
		if c.typ != "tEXt" {
			continue
		}
		i := bytes.IndexByte(c.data, 0)
		if i < 0 {
			continue
		}
		k := string(c.data[:i])
		if _, dup := out[k]; !dup {
			out[k] = string(c.data[i+1:])
		}
	}
	return out
}

// ---- A1111 infotext -----------------------------------------------------

// samplerA1111 maps sd.cpp sample_method ids to AUTOMATIC1111 sampler names.
// Mirrored in web/src/api.js (SAMPLER_DISPLAY); keep them in sync.
var samplerA1111 = map[string]string{
	"euler": "Euler", "euler_a": "Euler a", "heun": "Heun", "dpm2": "DPM2",
	"dpm++2s_a": "DPM++ 2S a", "dpm++2m": "DPM++ 2M", "dpm++2mv2": "DPM++ 2M v2",
	"dpm++2m_sde": "DPM++ 2M SDE", "dpm++2m_sde_bt": "DPM++ 2M SDE BT",
	"ipndm": "IPNDM", "ipndm_v": "IPNDM V", "lcm": "LCM", "ddim_trailing": "DDIM",
	"tcd": "TCD", "res_multistep": "ResMultistep", "res_2s": "RES 2S",
	"er_sde": "ER SDE", "euler_cfg_pp": "Euler CFG++", "euler_a_cfg_pp": "Euler a CFG++",
	"euler_ge": "Euler GE", "lms": "LMS",
}

func samplerDisplayName(id string) string {
	if v, ok := samplerA1111[strings.ToLower(id)]; ok {
		return v
	}
	return id
}

func fmtNum(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	return s
}

type LoraHash struct {
	Name  string // display name (stem)
	Hash  string // full sha256, may be ""
	Stemm string
}

type InfotextInput struct {
	Params        JobParams
	Seed          int64
	ModelName     string
	ModelHash     string // full sha256, may be ""
	LoraHashes    []LoraHash
}

// BuildInfotext renders the canonical A1111 `parameters` string embedded in the PNG.
func BuildInfotext(in InfotextInput) string {
	p := in.Params
	var b strings.Builder
	b.WriteString(strings.TrimSpace(p.Prompt))
	if strings.TrimSpace(p.NegativePrompt) != "" {
		b.WriteString("\nNegative prompt: " + strings.TrimSpace(p.NegativePrompt))
	}
	kv := []string{
		"Steps: " + strconv.Itoa(p.Steps),
		"Sampler: " + samplerDisplayName(p.Sampler),
	}
	if p.Scheduler != "" {
		kv = append(kv, "Schedule type: "+p.Scheduler)
	}
	kv = append(kv,
		"CFG scale: "+fmtNum(p.CFG),
		"Seed: "+strconv.FormatInt(in.Seed, 10),
		fmt.Sprintf("Size: %dx%d", p.Width, p.Height),
	)
	if in.ModelHash != "" {
		kv = append(kv, "Model hash: "+shortHash(in.ModelHash))
	}
	if in.ModelName != "" {
		kv = append(kv, "Model: "+in.ModelName)
	}
	if len(in.LoraHashes) > 0 {
		parts := make([]string, 0, len(in.LoraHashes))
		for _, lh := range in.LoraHashes {
			if lh.Hash != "" {
				parts = append(parts, fmt.Sprintf("%s:%s", lh.Name, shortHash(lh.Hash)))
			} else {
				parts = append(parts, lh.Name)
			}
		}
		kv = append(kv, fmt.Sprintf("Lora hashes: \"%s\"", strings.Join(parts, ", ")))
	}
	if p.ClipSkip > 1 {
		kv = append(kv, "Clip skip: "+strconv.Itoa(p.ClipSkip))
	}
	b.WriteString("\n")
	b.WriteString(strings.Join(kv, ", "))
	return b.String()
}

// ---- sdui JSON chunk ----------------------------------------------------

func BuildSduiJSON(inf InfotextInput, components map[string]map[string]string, loras []map[string]any) string {
	m := map[string]any{
		"app":    "sdui",
		"family": inf.Params.Family,
		"variant": inf.Params.Recipe,
		"model": map[string]any{"name": inf.ModelName, "sha256": inf.ModelHash},
		"components": components,
		"loras": loras,
		"params": map[string]any{
			"prompt": inf.Params.Prompt, "negative_prompt": inf.Params.NegativePrompt,
			"sampler": inf.Params.Sampler, "scheduler": inf.Params.Scheduler,
			"steps": inf.Params.Steps, "cfg": inf.Params.CFG, "seed": inf.Seed,
			"width": inf.Params.Width, "height": inf.Params.Height,
			"clip_skip": inf.Params.ClipSkip,
		},
	}
	b, err := json.Marshal(m)
	if err != nil {
		return ""
	}
	return string(b)
}

// ---- infotext parser (gallery resync / reuse) ---------------------------

type ParsedInfotext struct {
	Prompt, NegativePrompt string
	Steps                  int
	Sampler                string
	Scheduler              string
	CFG                    float64
	Seed                   int64
	Width, Height          int
	ModelName, ModelHash   string
	LoraHashes             string
	ClipSkip               int
	Parameters             string
}

var (
	reKV      = regexp.MustCompile(`^([A-Za-z ]+):\s*(.*)$`)
	reSize    = regexp.MustCompile(`^(\d+)x(\d+)$`)
)

// ParseInfotext is a tolerant A1111 parser: only the last line is treated as
// the key/value parameter line, so commas inside prompts don't confuse it.
func ParseInfotext(text string) ParsedInfotext {
	out := ParsedInfotext{Parameters: text}
	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return out
	}
	rest := lines
	// parameter line = last non-empty line if it parses as >=2 known keys
	lastIdx := len(lines) - 1
	for lastIdx > 0 && strings.TrimSpace(lines[lastIdx]) == "" {
		lastIdx--
	}
	paramLine := ""
	if lastIdx >= 0 && looksLikeParamLine(lines[lastIdx]) {
		paramLine = lines[lastIdx]
		rest = lines[:lastIdx]
	}
	promptLines := []string{}
	for i, ln := range rest {
		if i == 0 && strings.HasPrefix(ln, "Negative prompt:") {
			out.NegativePrompt = strings.TrimSpace(strings.TrimPrefix(ln, "Negative prompt:"))
			promptLines = append(promptLines, rest[1:]...)
			break
		}
		if strings.HasPrefix(ln, "Negative prompt:") && i > 0 {
			out.NegativePrompt = strings.TrimSpace(strings.TrimPrefix(ln, "Negative prompt:"))
			promptLines = append(promptLines, rest[:i]...)
			promptLines = append(promptLines, rest[i+1:]...)
			break
		}
		_ = i
	}
	if out.NegativePrompt == "" && len(promptLines) == 0 {
		promptLines = rest
	}
	out.Prompt = strings.Join(promptLines, "\n")
	if paramLine == "" {
		return out
	}
	for _, part := range splitParams(paramLine) {
		m := reKV.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			continue
		}
		key, val := strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
		switch key {
		case "Steps":
			out.Steps, _ = strconv.Atoi(val)
		case "Sampler":
			out.Sampler = val
		case "Schedule type":
			out.Scheduler = val
		case "CFG scale":
			out.CFG, _ = strconv.ParseFloat(val, 64)
		case "Seed":
			out.Seed, _ = strconv.ParseInt(val, 10, 64)
		case "Size":
			if sm := reSize.FindStringSubmatch(val); sm != nil {
				out.Width, _ = strconv.Atoi(sm[1])
				out.Height, _ = strconv.Atoi(sm[2])
			}
		case "Model":
			out.ModelName = val
		case "Model hash":
			out.ModelHash = val
		case "Lora hashes":
			out.LoraHashes = val
		case "Clip skip":
			out.ClipSkip, _ = strconv.Atoi(val)
		}
	}
	return out
}

var knownParamKeys = map[string]bool{
	"Steps": true, "Sampler": true, "Schedule type": true, "CFG scale": true,
	"Seed": true, "Size": true, "Model": true, "Model hash": true,
	"Lora hashes": true, "Clip skip": true, "Variation seed": true, "ENSD": true,
}

func looksLikeParamLine(line string) bool {
	hits := 0
	for _, part := range splitParams(line) {
		m := reKV.FindStringSubmatch(strings.TrimSpace(part))
		if m != nil && knownParamKeys[strings.TrimSpace(m[1])] {
			hits++
		}
	}
	return hits >= 2
}

// splitParams splits on ", " but keeps quoted segments (Lora hashes: "a:1, b:2") intact.
func splitParams(line string) []string {
	var out []string
	var cur strings.Builder
	inQ := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == '"' {
			inQ = !inQ
			cur.WriteByte(c)
			continue
		}
		if !inQ && c == ',' && i+1 < len(line) && line[i+1] == ' ' {
			out = append(out, cur.String())
			cur.Reset()
			i++
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
