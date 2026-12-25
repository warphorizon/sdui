<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { offset, flip, shift, useFloating } from '@floating-ui/vue'
import { samplerLabel } from '../api.js'
import { fmtSeed } from '../lib/format.js'

const props = defineProps({
  jobs: { type: Array, default: () => [] }, // newest first (leftmost = latest queued)
  selectedId: String,
})
const emit = defineEmits(['select', 'cancel'])

const stripRef = ref(null)
const popOpen = ref(false)
const popJob = ref(null)
const anchorEl = ref(null)
const popRef = ref(null)
const { floatingStyles } = useFloating(anchorEl, popRef, {
  placement: 'top',
  middleware: [offset(8), flip(), shift({ padding: 8 })],
})

// Keep the selected thumb visible when selection moves by ←/→ keyboard
// navigation (or any other programmatic selection) beyond the visible strip.
watch(() => props.selectedId, async () => {
  await nextTick()
  const idx = props.jobs.findIndex((j) => j.id === props.selectedId)
  if (idx < 0) return
  stripRef.value?.querySelectorAll('.qthumb')?.[idx]?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
})

function pct(job) {
  if (job.preview_total_steps && job.preview_step != null) return Math.round((job.preview_step / job.preview_total_steps) * 100)
  if (job.progress_total && job.progress_completed != null) return Math.round((job.progress_completed / job.progress_total) * 100)
  return null
}

function onThumbClick(job, ev) {
  emit('select', job)
  if (job.status === 'queued') {
    popJob.value = job
    anchorEl.value = ev.currentTarget
    popOpen.value = true
  } else {
    popOpen.value = false
  }
}

function closePop() { popOpen.value = false }

function onDocMouseDown(e) {
  if (popOpen.value && popRef.value && !popRef.value.contains(e.target) && anchorEl.value && !anchorEl.value.contains(e.target)) {
    closePop()
  }
}
function onStripScroll() { closePop() }

// A vertical mouse wheel does not reliably drive a horizontal-only scroller,
// so convert wheel-up/down over the strip into horizontal scrolling.
function onStripWheel(e) {
  const el = stripRef.value
  if (!el) return
  if (Math.abs(e.deltaY) > Math.abs(e.deltaX)) {
    const unit = e.deltaMode === 1 ? 40 : 1 // deltaMode 1 = lines (Firefox)
    el.scrollLeft += e.deltaY * unit
    e.preventDefault()
  }
}

onMounted(() => {
  document.addEventListener('mousedown', onDocMouseDown)
  stripRef.value?.addEventListener('wheel', onStripWheel, { passive: false })
})
onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onDocMouseDown)
  stripRef.value?.removeEventListener('wheel', onStripWheel)
})

defineExpose({ closePop })
</script>

<template>
  <div class="queue-wrap">
    <div ref="stripRef" class="queue-strip" @scroll.passive="onStripScroll">
      <div v-if="!jobs.length" class="d-flex align-items-center text-secondary small px-1">
        <i class="bi bi-collection me-2"></i>Queue &amp; recent images will show up here (newest on the left).
      </div>
      <button
        v-for="job in jobs" :key="job.id"
        class="qthumb" :class="{ selected: job.id === selectedId }"
        :title="job.params.prompt"
        @click="onThumbClick(job, $event)"
      >
        <img v-if="job.status === 'completed'" :src="`/api/images/${job.id}/thumb`" :alt="job.params.prompt" loading="lazy" />
        <img v-else-if="job.status === 'running' && job.preview_b64" :src="job.preview_b64" alt="preview" />
        <span v-else-if="job.status === 'running'" class="q-badge"><i class="bi bi-arrow-repeat spin-slow"></i></span>
        <span v-else class="q-badge"><i class="bi bi-clock"></i></span>
        <span v-if="job.status === 'running' && pct(job) != null" class="q-pct">{{ pct(job) }}%</span>
        <span v-if="job.status === 'running'" class="q-prog"><div :style="{ width: (pct(job) ?? 5) + '%' }"></div></span>
      </button>
    </div>

    <Teleport to="body">
      <div v-if="popOpen && popJob" ref="popRef" class="fpop" :style="floatingStyles">
        <div class="d-flex justify-content-between align-items-start gap-2">
          <span class="badge text-bg-secondary"><i class="bi bi-clock me-1"></i>Queued</span>
          <button class="btn-close btn-close-white btn-sm" @click="closePop"></button>
        </div>
        <div class="small prompt-text text-truncate mt-2" :title="popJob.params.prompt">{{ popJob.params.prompt || '(no prompt)' }}</div>
        <div class="small text-secondary mono-small mt-1">
          {{ samplerLabel(popJob.params.sampler) }} · {{ popJob.params.scheduler || '—' }} · {{ popJob.params.steps }} steps
          · cfg {{ popJob.params.cfg }} · seed {{ fmtSeed(popJob.params.seed, popJob.resolved_seed) }}
          · {{ popJob.params.width }}×{{ popJob.params.height }}
        </div>
        <button class="btn btn-sm btn-outline-danger w-100 mt-2" @click="emit('cancel', popJob.id); closePop()">
          <i class="bi bi-x-circle me-1"></i>Cancel job
        </button>
      </div>
    </Teleport>
  </div>
</template>
