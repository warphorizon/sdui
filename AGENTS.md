# AGENTS.md — sdui

A local web UI for txt2img inference against an **already-running** [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp) `sd-server` (source snapshot in `stable-diffusion.cpp-master/`, runtime install in `../sd/`). It supports **SDXL** and **MOSS-Image** only. The sd.cpp "recipe" concept must never appear in the UI — it is translated away in the Go backend.

> **Keep this file updated.** Any change to behavior, config, API shape, layout semantics, or file layout must be reflected here in the same change.

## Hard rules

1. **Never start, stop, or manage `sd-server`.** It is already running (default `http://127.0.0.1:8368`). This app only talks HTTP to it. Do not add process management.
2. **No recipe vocabulary in the UI.** Backend fields may be called `recipe` internally (`data/` JSON, `/api/catalog` payload), but the frontend shows only: family (**SDXL** / **MOSS-Image**) → variant → component file selects (Diffusion model / Checkpoint, Text encoder, Tokenizer, VAE, TAE, …).
3. **Stdlib-only Go backend.** No third-party Go modules. Frontend deps are only: `vue`, `bootstrap`, `bootstrap-icons`, `@floating-ui/vue`, `vite` (dev).
4. **Full-viewport app layout.** No page scroll on the Generate view; panes handle their own overflow. Keep it that way.
5. **Every generated PNG gets Civitai/A1111-compatible metadata** (see "Image metadata" below). Never ship an image without it.
6. `stable-diffusion.cpp-master/` is a read-only reference snapshot — do not edit or commit it (gitignored). `../sd/` is the user's runtime — never write into it except reading model files for hashing.

## Architecture

```
Browser (Vue 3 + Bootstrap 5 + Floating UI, built by Vite into web/dist)
  │  REST /api/*  +  SSE GET /api/events
Go server (this repo, stdlib only, embeds web/dist)
  │  owns queue, presets, settings, image store, metadata embedding, file hashing
  ▼
sd-server (user-managed, NOT controlled by us)
     POST /sdcpp/v1/img_gen   (async job, explicit model selection per request)
     GET  /sdcpp/v1/jobs/{id} (progress + preview + result)
     POST /sdcpp/v1/jobs/{id}/cancel
     GET  /sdcpp/v1/{recipes,model-files,capabilities,models/status}
```

Why our own queue in Go instead of submitting everything to sd.cpp at once: the sd-server stays the current model per submitted job; serializing submissions from one worker keeps model switching, cancellation, metadata embedding, and UI state consistent, and survives sd.cpp restarts predictably (interrupted jobs become `failed` with a retry action).

### sd.cpp facts this code relies on (verified against the in-tree source + live server)

- Native API is async: `POST /sdcpp/v1/img_gen` → `202 {id, poll_url}`. Poll `GET /sdcpp/v1/jobs/{id}`.
- Job JSON: `status` ∈ `queued|generating|completed|failed|cancelled`; `progress{stage,detail,pass,completed,total,unit,elapsed_ms}`; while generating (with `preview:"proj"`) `preview{pass,step,total_steps,b64_json}`; completed → `result{output_format, images:[{index,b64_json,generation_info}]}`; `error{code,message}`.
- Model selection per request: `"model":{"recipe":"<id>","models":{<slot>:<fileId>}}}` where fileIds come from `GET /sdcpp/v1/model-files` (`id` field, e.g. `diffusion_models/x.safetensors`, may be `@root/...`-qualified). Omitting `model` uses the server's *current* model (503 `model_not_loaded` if none — the live server currently starts empty, so we always send a selection unless the user explicitly picks "server current").
- LoRAs: structured only, `<lora:...>` prompt tags are unsupported. Send `lora:[{path,multiplier,is_high_noise:false}]` using `path` **verbatim from `GET /sdcpp/v1/capabilities` → `loras[]`** (bare filename for the first root). The server rejects unknown paths.
- Recipes (builtin, from `examples/server/recipes/*.json`): SDXL = `sdxl-checkpoint` (slots: `model`✓, `vae`, `tae`; size_multiple 64; defaults steps 20/cfg 5), `sdxl-turbo` (same slots; steps 1/cfg 1). `sdxl-controlnet`/`sdxl-inpainting` are **excluded** from the UI. MOSS = `moss-image-base`, `moss-image-sft` (slots: `diffusion_model`✓, `llm`✓ Qwen3.5-9B, `tokenizer`✓, `vae`, `tae`; **required_any vae|tae**; size_multiple 16; defaults steps 20/cfg 3/euler/discrete/flow_shift 5).
- `size_multiple` alignment (64 SDXL / 16 MOSS) is applied in the frontend when computing dimensions from megapixels/aspect. Also snap manual W/H inputs to it.
- Capabilities give the sampler/scheduler name lists — frontend must use those (fall back to built-in lists if the server is unreachable). SDXL-flavored default: `dpm++2m` + `karras`; MOSS default: `euler` + `discrete`.
- `POST /sdcpp/v1/models/refresh` rescans recipes/files on the server.

## Repository layout

```
AGENTS.md            this file
README.md            user-facing summary
config.example.json  copy to config.json (gitignored), or use env vars
build.bat / build.sh bun install + vite build + go build → sdui.exe
main.go              entrypoint: config, embed web/dist, HTTP server
config.go            config.json + env overrides
api.go               /api/* handlers + SSE hub
store.go             jobs/presets/settings/hashes JSON persistence (data/)
sdclient.go          sd.cpp HTTP client (catalog, submit, poll, cancel)
worker.go            serial queue worker: submit → poll → save image → embed metadata
metadata.go          PNG tEXt/iTXt rewrite (A1111 "parameters" + "sdui" JSON), infotext builder/parser
hash.go              SHA256 file cache (Civitai hashes), path resolution
thumbs.go            cached JPEG thumbnails (stdlib image only)
web/
  package.json / vite.config.js / index.html
  src/main.js        Vue + Bootstrap CSS/JS + icons bootstrap
  src/api.js         fetch wrapper, SSE subscription, sampler display names
  src/App.vue        shell: top nav (Generate/Gallery/History), server status chip
  src/components/GenerateView.vue   2-pane layout, queue state, selection state
  src/components/StagePane.vue      main preview / running preview / queued info card
  src/components/QueueStrip.vue     horizontal newest-first thumbnail strip + queued popover
  src/components/SettingsPane.vue   right-pane Generate tab (prompts…sampling, floating Generate btn)
  src/components/LoraSelector.vue   tag-input + autocomplete + Floating UI strength popover (0.1 steps, wheel + typing)
  src/components/AspectPicker.vue   vertical & horizontal aspect rows with shape tiles, megapixel + W/H
  src/components/ModelPane.vue      right-pane Model tab (family/variant/components + presets list)
  src/components/PresetDrawer.vue   right-side drawer: view/edit/save/confirm preset
  src/components/GalleryView.vue    latest-first grid
  src/components/Lightbox.vue       fullscreen viewer (←/→ keyboard + buttons) w/ generation details
  src/components/HistoryView.vue    all-jobs table (retry/cancel/delete/view)
  src/lib/format.js                 duration/size/date formatting
  dist/                Vite output, embedded into the Go binary (gitignored except .gitkeep)
data/                  runtime state, gitignored: outputs/*.png, thumbs/*.jpg, jobs.json, presets.json, settings.json, hashes.json
stable-diffusion.cpp-master/  reference snapshot (gitignored, read-only)
```

## Config

`config.json` next to the binary (or cwd), every field overridable by env:

| JSON key | Env | Default | Meaning |
|---|---|---|---|
| `addr` | `SDUI_ADDR` | `:8080` | this UI server listen addr |
| `sdcpp_base_url` | `SDCPP_BASE_URL` | `http://127.0.0.1:8368` | running sd-server |
| `sdcpp_api_key` | `SDCPP_API_KEY` | `` | sent as `Authorization: Bearer …`; never exposed to the browser |
| `data_dir` | `SDUI_DATA_DIR` | `data` | jobs/presets/settings/images |
| `sdcpp_cwd` | `SDCPP_CWD` | `../sd` | sd-server working dir; model-files `path` values are relative to it (used for hashing) |
| `model_dirs` | `SDUI_MODEL_DIRS` (`;`-separated) | `["../sd/models"]` | extra roots searched by `relative_path` when hashing |

## Running

```sh
# build everything (needs bun + go on PATH)
build.bat            # Windows        → sdui.exe (embeds web/dist)
# or: cd web && bun install && bun run build && cd .. && go build -o sdui.exe .
# dev frontend with HMR (Vite proxies /api → :8080):
(cd web && bun run dev)
# run (sd-server must already be up)
./sdui.exe           # → http://127.0.0.1:8080
```

Point the app at a mock/different sd-server only via env (`SDCPP_BASE_URL`) for testing. Never commit a real API key.

## Backend API (`/api/*`, JSON)

| Route | Purpose |
|---|---|
| `GET /api/health` | `{ok, sdcpp_reachable, sdcpp_base_url, started_at}` (`started_at` = backend process boot; the Generate queue strip only shows jobs from this session) |
| `GET /api/catalog` | sanitized families/variants/slots/files/loras/samplers/schedulers + server current-model status. Cached 30 s. `?refresh=1` forces `POST /sdcpp/v1/models/refresh` + refetch. Returns `reachable:false` (200) when sd.cpp is down so Gallery/History still work. |
| `POST /api/jobs` | queue a generation. Body = full settings snapshot (see `JobParams` in `store.go`). 201 + job. Validation errors are `400 {error}`. |
| `GET /api/jobs?limit&offset&status` | newest-first job list (light: no preview bytes except current running job's latest preview) |
| `GET /api/jobs/:id` | one job incl. latest `preview_b64` (data URL) when running |
| `POST /api/jobs/:id/cancel` | queued → cancelled locally; running → forwarded to sd.cpp cancel |
| `POST /api/jobs/:id/retry` | clone params into a new queued job |
| `DELETE /api/jobs/:id` | remove history record (terminal jobs only; image file deleted too if job completed) |
| `GET /api/images?limit&offset` | completed images, latest first, with parsed generation details |
| `GET /api/images/:id` | one image + full details (`parameters` text etc.) |
| `GET /api/images/:id/file` | PNG served **inline with `Content-Disposition: inline; filename="<backend filename>"`** so browser Save-As keeps the on-disk name (`?download=1` → `attachment`, same filename). Thumbs likewise carry their thumb filename. |
| `GET /api/images/:id/thumb` | cached JPEG thumbnail ≈384 px |
| `DELETE /api/images/:id` | delete PNG + thumb + job record |
| `GET/POST /api/presets`, `GET/PUT/DELETE /api/presets/:id` | preset CRUD; a preset is a full settings snapshot (model selection + prompts + sampling + size) |
| `GET/PUT /api/settings` | persisted UI form state (restores after refresh) |
| `GET /api/events` | SSE stream: `{"type":"job","job":{…light…}}` on every job change + 15 s heartbeats |

Unknown `/` paths serve the SPA with 200; `/api/*` unknown → 404 JSON.

## Job lifecycle & queue semantics

- One Go worker goroutine processes jobs **serially**, oldest `queued` first. Each submission **always carries the job's stored model selection** (unless the stored variant is empty = "server current").
- Statuses (ours): `queued → running → completed | failed | cancelled`. Server `generating` maps to our `running` (with `stage`, `progress_completed/total`, live `preview`).
- Submit failure (sd.cpp unreachable / 4xx): job → `failed` with the server's error message verbatim. Poll failures mid-run: keep polling, status stays `running`, `server_unreachable:true` in the light payload.
- Cancel: queued jobs cancel instantly without touching sd.cpp. Running jobs call sd.cpp cancel; final status comes from polling (`cancelled`).
- Queue-strip ordering (frontend): newest first = **leftmost is the latest queued**. Strip is **session-scoped**: `queued`+`running` plus `completed` jobs created at/after backend `started_at` (from `/api/health`); earlier sessions' images live in Gallery/History. Failed/cancelled never enter the strip.
- Clicking a strip thumbnail: completed → show image in stage; running → stage shows live preview (SSE/`preview_b64`) + progress; queued → stage shows an info card (positive prompt, sampler, scheduler, steps, seed, size) **and** a Floating UI popover anchored to the thumbnail with the same info + Cancel button.
- On backend restart: persisted `queued`/`running` jobs become `failed` ("interrupted by server restart — use Retry"). Output PNGs with no job record are re-imported by scanning `data/outputs/` and parsing embedded metadata.

## Image metadata (Civitai/A1111 compatibility) — `metadata.go`

On completion the worker decodes the result PNG, **strips every existing `tEXt`/`iTXt`/`zTXt` chunk**, and inserts after `IHDR`:

1. `tEXt parameters` — canonical A1111 infotext:
   ```
   <positive prompt>
   Negative prompt: <negative>            (line omitted when empty)
   Steps: N, Sampler: <A1111 name>, Schedule type: <scheduler>, CFG scale: X, Seed: S, Size: WxH, Model hash: <sha256[:10]>, Model: <name>, Lora hashes: "<lora>:<hash10>, …", Clip skip: 2, …
   ```
   (`Model hash`/`Model`/`Lora hashes`/`Clip skip` omitted when unknown/not applicable.) Sampler display names map sd.cpp ids → A1111 names (`dpm++2m`→`DPM++ 2M`, `euler_a`→`Euler a`, …) in `web/src/api.js` and mirrored in Go.
2. `tEXt sdui` — JSON: `{app, family, variant(recipe id internal), components:{slot:{file,sha256}}, model:{name,file,sha256}, loras:[{name,path,weight,sha256}], vae:{…}, params:{…}}` with **full** SHA256 hashes for exact Civitai matching.

Hashes: SHA256 of the actual model/LoRA/component files on disk (`hash.go`), cached in `data/hashes.json` keyed by absolute path+size+mtime. Resolution order: `sdcpp_cwd` + model-files `path` → each `model_dirs` + `relative_path` → as-is. When sd.cpp runs on another machine the files may be unreachable: hashes are then empty and omitted from the infotext (best effort, documented limitation). For split-component models the `Model`/`Model hash` refer to the diffusion/checkpoint file; all component hashes are in the `sdui` chunk.

## Frontend notes

- Flex overflow gotchas: `.gen-layout`, `.stage-col` and `.queue-wrap` all need `min-width: 0` — without it the nowrap queue strip's min-content widens the whole page instead of scrolling inside `.queue-strip`. `.queue-wrap` also needs `flex: 0 0 auto` — with the default `flex-shrink: 1` it gets vertically squeezed whenever the stage image's basis is large. The strip itself is `width:100%; min-width:0; overflow-x:auto` and converts vertical mouse-wheel over it into horizontal scrolling in `QueueStrip` (native wheel does not reliably drive horizontal-only scrollers). Note `min-w-0` is a **local** utility defined in `app.css` (Bootstrap has no such class), and `.prompt-text.text-truncate` needs its explicit `white-space: nowrap` override or `.prompt-text`'s `pre-wrap` wins at equal specificity — stage-bar and queue-popover prompts are single-line ellipsis truncations (full text in `title`). The stage-bar is **not** an overlay: it is a static in-flow footer docked below `.stage-media` (`.stage-media`/`.stage-media-main` need `min-width: 0; min-height: 0` so the image area shrinks to fit instead of being covered), showing only prompt + meta. The completed image's action buttons live separately in a vertical rail (`.stage-rail`, ~54px wide) docked along the right edge of `.stage-media` beside the image — that costs a little width instead of ~110px of bar height, and the image is never covered (the rail is in-flow, not absolute). The meta line under the prompt (`.stage-meta`: time · seed · step · sampler/scheduler · cfg · name) is `flex-wrap: nowrap; overflow: hidden` with non-shrinking spans, so at narrow stage widths trailing spans clip at the right edge (name first, then cfg) instead of wrapping or widening the page — the left-to-right order is the keep-priority order.
- Keyboard: ←/→ in the Generate tab steps the stage selection through the queue-strip thumbs (`stripJobs`, newest-first — → is the next older/right thumb, ← the newer/left one, clamped at the ends; `QueueStrip` scrolls the selected thumb into view). Guards keep native arrow behavior elsewhere: inactive when another top-level view is shown (the `active` prop — views are `v-show`-mounted), while the Lightbox or preset drawer is open, with Alt/Ctrl/Meta held, and while focus is in an input/textarea/select/contentEditable (prompt caret, sliders, number steppers).
- State: `GenerateView` owns the form state object; `App` owns view switching + server-status. Form state auto-saves (debounced 500 ms) to `PUT /api/settings` and is restored on load. Preset *Apply* overwrites the form state (and switches the Model tab selection); *Save current as preset* snapshots the live form (`serializeForm()` — backend `JobParams` keys **only**, the API decodes strictly and rejects unknown fields like UI-only `seed_random`; random seed travels as `seed: -1`). Both right-pane tabs stay mounted (`v-show`, per-tab scroll preserved) so switching tabs never loses values. Family/variant switches preserve user-customized sampling/size: a field only adopts the new variant's default when it still equals the previous variant's default; re-clicking the active family is a no-op.
- LoRA selector: badges inside the text input; clicking/focusing with an empty query shows **all** not-yet-added LoRAs in a height-capped (300px) scrollable Floating UI dropdown, typing filters it; Enter/click adds at weight 1.0. Clicking a badge opens a Floating UI popover: range slider + numeric field, **0.1 steps**, mouse-wheel over the popover adjusts ±0.1, typing sets the value (clamped −2.0…3.0), plus Remove. Weights round to 1 decimal.
- Aspect picker: one row of portrait ratios (9:16, 2:3, 3:4, 4:5), one row of landscape/square (1:1, 4:3, 3:2, 16:9, 21:9), each a tile whose inner rectangle is drawn at that ratio; **1:1 at 1 MP is the default**. Megapixels is a free-text number box (default 1) × ratio → W×H snapped to the variant's `size_multiple`. Manual W/H editing **preserves the selected tile ratio** (the other dimension follows, MP resyncs); only a "custom" ratio (no tile active, e.g. restored non-tile size) leaves dimensions independent.
- Negative prompt lives in a Bootstrap accordion, **collapsed by default**. SDXL-only extras (Clip skip) and MOSS-only extras (none shown; server defaults incl. flow_shift apply) render only for the active family.
- The floating **Generate / Queue** button is pinned at the bottom of the right pane (`GenerateView` `.side-foot`, both tabs). It always queues with the current form snapshot, even from the Model tab.
- Gallery: CSS grid, latest first, thumb endpoint images; click → `Lightbox` (fullscreen dialog, image + full generation details incl. raw `parameters`, copy-prompt + reuse-settings + download + delete; ←/→ buttons **and** keyboard, Esc closes).
- History: table of every job (status badge, time, prompt excerpt, sampler/scheduler/steps/seed/size, model), actions: View (completed), Cancel (queued/running), Retry (failed/cancelled/completed params → new job), Delete record.

## Conventions

- Go: stdlib only; errors returned as `{"error":"…"}` with proper status codes; all persisted JSON written atomically (tmp + rename); mutex-guarded store; SSE hub is the only push channel (frontend polls as fallback only when SSE is disconnected).
- Vue: `<script setup>`, Bootstrap utility classes first, custom CSS only for layout/animation; no router/page reloads — views are component switches; no global state library.
- Keep file/route names exactly as documented above; update this file whenever they change.
- Dates: backend stores RFC3339 UTC strings; frontend formats locally.

## Verification checklist (run before calling a change done)

```sh
cd web && bun install && bun run build        # frontend builds clean
go vet ./... && go build -o sdui.exe .        # backend builds clean (embeds fresh web/dist)
```

- **This machine is a potato laptop — keep any real-generation smoke test tiny: 0.25 MP (512×512) and low steps (≤8).** Prefer a mock sd-server for end-to-end checks (a throwaway mock implementing the `/sdcpp/v1/*` shapes above was used for the first end-to-end pass: queue → preview → completed → metadata → gallery → presets → cancel/retry all verified, no real GPU generation).
- Read-only live check (safe, no generation): run with `SDCPP_BASE_URL=http://127.0.0.1:8368`, open UI → catalog shows SDXL (checkpoint/turbo) + MOSS (base/SFT), defaults and feature flags correct.
- If you do run one real generation, check the saved PNG's `tEXt parameters` chunk (`Model hash`, `Lora hashes`) — hashing real files under `../sd/models` is verified working.
