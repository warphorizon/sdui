<script setup>
import { computed, ref } from 'vue'
import { samplerLabel } from '../api.js'
import { fmtDate, fmtSeed } from '../lib/format.js'
import Lightbox from './Lightbox.vue'

const props = defineProps({
  job: Object,
  completedJobs: { type: Array, default: () => [] },
  queuePosition: { type: Number, default: null },
})
const emit = defineEmits(['cancel', 'delete', 'reuse'])

const lightboxIndex = ref(null)
const lightboxImages = computed(() =>
  props.completedJobs.map((j) => ({
    id: j.id,
    url: `/api/images/${j.id}/file`,
    thumb_url: `/api/images/${j.id}/thumb`,
    width: j.image_width || j.params.width,
    height: j.image_height || j.params.height,
    created_at: j.created_at,
    completed_at: j.completed_at,
    params: j.params,
    resolved_seed: j.resolved_seed,
    model_name: j.model_name,
    parameters: j.parameters,
  })))

const progressPct = computed(() => {
  const j = props.job
  if (!j || j.status !== 'running') return null
  if (j.preview_total_steps && j.preview_step != null) return Math.round((j.preview_step / j.preview_total_steps) * 100)
  if (j.progress_total && j.progress_completed != null) return Math.round((j.progress_completed / j.progress_total) * 100)
  return null
})

function openLightbox() {
  if (!props.job || props.job.status !== 'completed') return
  const i = lightboxImages.value.findIndex((im) => im.id === props.job.id)
  lightboxIndex.value = i >= 0 ? i : 0
}

function copyText(text) {
  navigator.clipboard?.writeText(text || '').catch(() => {})
}
</script>

<template>
  <div class="stage-area">
    <!-- nothing selected / no jobs yet -->
    <div v-if="!job" class="stage-media">
      <div class="stage-media-main">
        <div class="stage-placeholder">
          <i class="bi bi-image" style="font-size: 3.2rem"></i>
          <p class="mt-3 mb-1">Nothing here yet</p>
          <p class="small text-secondary">Write a prompt, pick your model on the right, then hit <strong>Generate / Queue</strong>.<br>
          Your queue thumbnails will appear below — newest on the left.</p>
        </div>
      </div>
    </div>

    <!-- completed -->
    <template v-else-if="job.status === 'completed'">
      <div class="stage-media">
        <div class="stage-media-main">
          <span class="badge text-bg-success stage-chip">
            <i class="bi bi-check-lg me-1"></i>Completed · {{ job.image_width || job.params.width }}×{{ job.image_height || job.params.height }}
          </span>
          <img class="stage-img" :src="`/api/images/${job.id}/file`" :alt="job.params.prompt" @dblclick="openLightbox" />
        </div>
        <div class="stage-rail">
          <button class="btn btn-sm btn-outline-light" title="Fullscreen" @click="openLightbox"><i class="bi bi-arrows-fullscreen"></i></button>
          <a class="btn btn-sm btn-outline-light" title="Download PNG" :href="`/api/images/${job.id}/file?download=1`"><i class="bi bi-download"></i></a>
          <button class="btn btn-sm btn-outline-light" title="Reuse these settings" @click="emit('reuse', job.params)"><i class="bi bi-arrow-counterclockwise"></i></button>
          <button class="btn btn-sm btn-outline-light" title="Copy parameters" @click="copyText(job.parameters)"><i class="bi bi-clipboard"></i></button>
          <button class="btn btn-sm btn-outline-danger" title="Delete image" @click="emit('delete', job.id)"><i class="bi bi-trash"></i></button>
        </div>
      </div>
      <div class="stage-bar">
        <div class="flex-grow-1 min-w-0">
          <div class="small prompt-text text-truncate" :title="job.params.prompt">{{ job.params.prompt }}</div>
          <div class="small text-secondary mono-small stage-meta">
            <span>{{ fmtDate(job.completed_at || job.created_at) }}</span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>seed {{ fmtSeed(job.params.seed, job.resolved_seed) }}</span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>{{ job.params.steps }} steps</span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>{{ samplerLabel(job.params.sampler) }}<template v-if="job.params.scheduler"> / {{ job.params.scheduler }}</template></span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>cfg {{ job.params.cfg }}</span>
            <template v-if="job.model_name">
              <span class="stage-meta-sep" aria-hidden="true">·</span>
              <span :title="job.model_name">{{ job.model_name }}</span>
            </template>
          </div>
        </div>
      </div>
    </template>

    <!-- running: live preview -->
    <template v-else-if="job.status === 'running'">
      <div class="stage-media">
        <div class="stage-media-main">
          <span class="badge text-bg-primary stage-chip">
            <span class="spinner-border spinner-border-sm me-1" role="status"></span>
            {{ job.stage || 'generating' }}<span v-if="progressPct != null"> · {{ progressPct }}%</span>
            <span v-if="job.server_unreachable" class="ms-1">(server unreachable…)</span>
          </span>
          <img v-if="job.preview_b64" class="stage-img" :src="job.preview_b64" alt="live preview" />
          <div v-else class="stage-placeholder">
            <i class="bi bi-hourglass-split spin-slow" style="font-size: 2.6rem"></i>
            <p class="mt-2 small">{{ job.detail || 'Preparing…' }}</p>
          </div>
        </div>
      </div>
      <div class="stage-bar">
        <div class="flex-grow-1 min-w-0">
          <div v-if="progressPct != null" class="progress mb-1" style="height:6px">
            <div class="progress-bar" :style="{ width: progressPct + '%' }"></div>
          </div>
          <div class="small prompt-text text-truncate" :title="job.params.prompt">{{ job.params.prompt }}</div>
          <div class="small text-secondary mono-small stage-meta">
            <span>{{ fmtDate(job.created_at) }}</span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>seed {{ fmtSeed(job.params.seed, job.resolved_seed) }}</span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span v-if="job.preview_step && job.preview_total_steps">step {{ job.preview_step }}/{{ job.preview_total_steps }}</span>
            <span v-else>{{ job.params.steps }} steps</span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>{{ samplerLabel(job.params.sampler) }}<template v-if="job.params.scheduler"> / {{ job.params.scheduler }}</template></span>
            <span class="stage-meta-sep" aria-hidden="true">·</span>
            <span>cfg {{ job.params.cfg }}</span>
            <template v-if="job.model_name">
              <span class="stage-meta-sep" aria-hidden="true">·</span>
              <span :title="job.model_name">{{ job.model_name }}</span>
            </template>
          </div>
        </div>
        <button class="btn btn-sm btn-outline-danger flex-shrink-0" @click="emit('cancel', job.id)">
          <i class="bi bi-x-circle me-1"></i>Cancel
        </button>
      </div>
    </template>

    <!-- queued: info card (positive prompt + sampling summary) -->
    <template v-else-if="job.status === 'queued'">
      <div class="stage-media">
        <div class="stage-media-main">
          <span class="badge text-bg-secondary stage-chip">
            <i class="bi bi-clock me-1"></i>Queued<span v-if="queuePosition"> · #{{ queuePosition }} in line</span>
          </span>
          <div class="stage-placeholder" style="max-width:560px;text-align:left">
            <div class="d-flex align-items-center gap-2 mb-2">
              <i class="bi bi-stars text-primary" style="font-size:1.4rem"></i>
              <strong>Waiting in queue</strong>
            </div>
            <p class="prompt-text mb-3" style="color:var(--bs-body-color)">{{ job.params.prompt || '(no prompt)' }}</p>
            <dl class="kv-grid mb-3">
              <dt>Sampler</dt><dd>{{ samplerLabel(job.params.sampler) }}</dd>
              <dt>Scheduler</dt><dd>{{ job.params.scheduler || '—' }}</dd>
              <dt>Steps</dt><dd>{{ job.params.steps }}</dd>
              <dt>CFG</dt><dd>{{ job.params.cfg }}</dd>
              <dt>Seed</dt><dd>{{ fmtSeed(job.params.seed, job.resolved_seed) }}</dd>
              <dt>Size</dt><dd>{{ job.params.width }}×{{ job.params.height }}</dd>
              <template v-if="job.params.loras?.length">
                <dt>LoRAs</dt>
                <dd>{{ job.params.loras.map(l => `${l.name || l.path} ×${Number(l.multiplier).toFixed(1)}`).join(', ') }}</dd>
              </template>
            </dl>
            <button class="btn btn-outline-danger btn-sm" @click="emit('cancel', job.id)">
              <i class="bi bi-x-circle me-1"></i>Cancel this job
            </button>
          </div>
        </div>
      </div>
    </template>

    <!-- failed/cancelled can be selected from history only, but be safe -->
    <template v-else>
      <div class="stage-media">
        <div class="stage-media-main">
          <span class="badge stage-chip" :class="job.status === 'failed' ? 'text-bg-danger' : 'text-bg-warning'">
            {{ job.status }}
          </span>
          <div class="stage-placeholder">
            <i class="bi" :class="job.status === 'failed' ? 'bi-exclamation-octagon' : 'bi-x-circle'" style="font-size:2.6rem"></i>
            <p class="small mt-2">{{ job.error || job.status }}</p>
            <button class="btn btn-outline-light btn-sm" @click="emit('reuse', job.params)">Reuse settings</button>
          </div>
        </div>
      </div>
    </template>

    <Lightbox
      v-if="lightboxIndex !== null"
      :images="lightboxImages"
      :index="lightboxIndex"
      @update:index="lightboxIndex = $event"
      @close="lightboxIndex = null"
      @reuse="(p) => { emit('reuse', p); lightboxIndex = null }"
      @deleted="(id) => { emit('delete', id); lightboxIndex = null }"
    />
  </div>
</template>
