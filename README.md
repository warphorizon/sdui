# sdui

A full-viewport web UI for **SDXL** and **MOSS-Image** text-to-image generation via an already-running [stable-diffusion.cpp](https://github.com/leejet/stable-diffusion.cpp) `sd-server`. Vue 3 + Bootstrap frontend, stdlib-only Go backend that owns the queue, presets, gallery, history, and Civitai/A1111-compatible PNG metadata.

See **[AGENTS.md](AGENTS.md)** for architecture, config, API, and contributor notes.

## Quick start

1. Start your sd-server as usual (default `http://127.0.0.1:8368`) — sdui never starts/stops it.
2. Build: `build.bat` (Windows) or `./build.sh` — needs `bun` and `go` on PATH.
3. Run `./sdui.exe`, open <http://127.0.0.1:8080>.

Config lives in `config.json` (copy `config.example.json`) or env vars (`SDCPP_BASE_URL`, `SDUI_ADDR`, `SDCPP_CWD`, …) — see AGENTS.md. Runtime state (images, queue, presets) is stored under `data/`.

## Features

- Generate view: 2-pane layout, live latent preview, generation queue thumbnail strip (newest leftmost), queued-job popovers with cancel.
- Prompts (negative collapsed by default), LoRA tag selector with per-LoRA weight popover (scroll/type, 0.1 steps), aspect-ratio tiles + megapixel sizing, sampler/scheduler/steps/CFG/seed.
- Model tab: SDXL / MOSS-Image families with per-component file selection (checkpoint/diffusion model, text encoders, tokenizer, VAE/TAE) and a preset system (add/view/edit/apply/delete via a right-side drawer).
- Gallery with fullscreen lightbox (arrow-key navigation) and a full job History with retry.
- Every PNG embeds A1111 `parameters` infotext (model + LoRA **SHA256 hashes** for Civitai matching) plus a detailed `sdui` metadata chunk.
