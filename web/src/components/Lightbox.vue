<script setup>
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { samplerLabel } from '../api.js'
import { fmtDate, fmtSeed } from '../lib/format.js'

const props = defineProps({
  images: { type: Array, default: () => [] }, // imageView objects, newest first
  index: { type: Number, default: 0 },
})
const emit = defineEmits(['update:index', 'close', 'reuse', 'deleted'])

const img = computed(() => props.images[props.index] || null)
const hasPrev = computed(() => props.index < props.images.length - 1) // list is newest-first: prev = next older? keep intuitive below
const hasNext = computed(() => props.index > 0)

function prev() { if (props.index < props.images.length - 1) emit('update:index', props.index + 1) }
function next() { if (props.index > 0) emit('update:index', props.index - 1) }
// Left arrow key → previous image in viewing order. The grid is newest-first,
// so "previous" visually is the newer neighbour (index-1) when moving left-to-right through time.
function onKey(e) {
  if (e.key === 'Escape') emit('close')
  else if (e.key === 'ArrowLeft') next()
  else if (e.key === 'ArrowRight') prev()
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

function details(im) {
  const p = im?.params || {}
  const parsed = im?.parsed || {}
  return [
    ['Model', im?.model_name || parsed.ModelName || p.recipe || '—'],
    ['Sampler', samplerLabel(p.sampler || parsed.Sampler)],
    ['Scheduler', p.scheduler || parsed.Scheduler || '—'],
    ['Steps', p.steps || parsed.Steps || '—'],
    ['CFG scale', p.cfg ?? parsed.CFG ?? '—'],
    ['Seed', fmtSeed(p.seed, im?.resolved_seed || parsed.Seed)],
    ['Size', `${im?.width || p.width || parsed.Width || '—'}×${im?.height || p.height || parsed.Height || '—'}`],
    ['Created', fmtDate(im?.created_at)],
  ]
}
function copyText(t) { navigator.clipboard?.writeText(t || '').catch(() => {}) }
</script>

<template>
  <div class="lightbox" role="dialog" aria-modal="true">
    <div class="d-flex align-items-center gap-2 px-3 py-2">
      <span class="text-secondary small">{{ index + 1 }} / {{ images.length }}</span>
      <span class="text-secondary small mono-small d-none d-md-inline">{{ img?.model_name || '' }}</span>
      <span class="ms-auto d-flex gap-1">
        <button class="btn btn-sm btn-outline-light" @click="emit('reuse', img.params)"><i class="bi bi-arrow-counterclockwise me-1"></i>Reuse settings</button>
        <a class="btn btn-sm btn-outline-light" :href="`${img.url}?download=1`"><i class="bi bi-download me-1"></i>Download</a>
        <button class="btn btn-sm btn-outline-danger" @click="emit('deleted', img.id)"><i class="bi bi-trash"></i></button>
        <button class="btn btn-sm btn-outline-light" @click="emit('close')"><i class="bi bi-x-lg"></i></button>
      </span>
    </div>

    <div class="lightbox-main">
      <div class="lightbox-imgwrap">
        <button v-if="hasNext" class="btn btn-dark btn-lg rounded-circle position-absolute start-0 ms-2 opacity-75" @click="next" title="Newer (←)">
          <i class="bi bi-chevron-left"></i>
        </button>
        <img v-if="img" class="lightbox-img" :src="img.url" :alt="img.params?.prompt || ''" />
        <button v-if="hasPrev" class="btn btn-dark btn-lg rounded-circle position-absolute end-0 me-2 opacity-75" @click="prev" title="Older (→)">
          <i class="bi bi-chevron-right"></i>
        </button>
      </div>

      <aside class="lightbox-side">
        <div class="small text-secondary mb-1">Prompt</div>
        <p class="prompt-text small">{{ img?.params?.prompt || img?.parsed?.Prompt || '—' }}</p>
        <template v-if="img?.params?.negative_prompt || img?.parsed?.NegativePrompt">
          <div class="small text-secondary mb-1">Negative prompt</div>
          <p class="prompt-text small">{{ img.params?.negative_prompt || img.parsed?.NegativePrompt }}</p>
        </template>
        <div class="small text-secondary mb-1 mt-3">Generation</div>
        <dl class="kv-grid mb-3">
          <template v-for="[k, v] in details(img)" :key="k">
            <dt>{{ k }}</dt><dd>{{ v }}</dd>
          </template>
          <template v-if="img?.params?.loras?.length">
            <dt>LoRAs</dt>
            <dd>{{ img.params.loras.map(l => `${l.name || l.path} ×${Number(l.multiplier).toFixed(1)}`).join(', ') }}</dd>
          </template>
          <template v-if="img?.parsed?.ModelHash">
            <dt>Model hash</dt><dd class="mono-small">{{ img.parsed.ModelHash }}</dd>
          </template>
          <template v-if="img?.parsed?.LoraHashes">
            <dt>LoRA hashes</dt><dd class="mono-small">{{ img.parsed.LoraHashes }}</dd>
          </template>
        </dl>
        <div class="d-flex justify-content-between align-items-center">
          <span class="small text-secondary">Embedded parameters</span>
          <button class="btn btn-xs btn-outline-secondary btn-sm" @click="copyText(img?.parameters)"><i class="bi bi-clipboard me-1"></i>Copy</button>
        </div>
        <pre class="mono-small mt-1 p-2 rounded" style="background:#0c0e11;white-space:pre-wrap;word-break:break-word">{{ img?.parameters || '(none embedded)' }}</pre>
      </aside>
    </div>
  </div>
</template>
