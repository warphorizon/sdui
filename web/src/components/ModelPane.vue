<script setup>
import { computed, ref } from 'vue'
import { samplerLabel } from '../api.js'

const props = defineProps({
  form: Object,
  catalog: Object,
  variant: Object,
  presets: { type: Array, default: () => [] },
})
const emit = defineEmits(['set-family', 'set-variant', 'refresh', 'open-preset', 'apply-preset', 'delete-preset'])

const families = computed(() => props.catalog?.families || [])
const currentFamily = computed(() => families.value.find((f) => f.id === props.form.family) || families.value[0])
const serverCurrent = computed(() => props.catalog?.current)
const canUseCurrent = computed(() => serverCurrent.value?.state === 'configured')

function filesForSlot(slot) {
  const cats = slot.categories?.length ? slot.categories : [slot.category].filter(Boolean)
  return (props.catalog?.files || []).filter((f) => cats.includes(f.category))
}
function slotMissing(slot) {
  return filesForSlot(slot).length === 0
}
const groupUnsatisfied = computed(() => {
  if (!props.variant?.required_any?.length) return []
  return props.variant.required_any.filter((g) => !g.some((s) => props.form.components?.[s]))
})

const confirmDeleteId = ref(null)
function askDelete(id) {
  if (confirmDeleteId.value === id) {
    emit('delete-preset', id)
    confirmDeleteId.value = null
  } else {
    confirmDeleteId.value = id
    setTimeout(() => { if (confirmDeleteId.value === id) confirmDeleteId.value = null }, 4000)
  }
}
function metaLine(p) {
  const parts = []
  if (p.family) parts.push(p.family === 'moss' ? 'MOSS-Image' : 'SDXL')
  if (p.width && p.height) parts.push(`${p.width}×${p.height}`)
  if (p.sampler) parts.push(samplerLabel(p.sampler))
  if (p.scheduler) parts.push(p.scheduler)
  if (p.steps) parts.push(`${p.steps} steps`)
  if (p.loras?.length) parts.push(`${p.loras.length} LoRA${p.loras.length > 1 ? 's' : ''}`)
  return parts.join(' · ')
}
</script>

<template>
  <div>
    <div class="d-flex align-items-center justify-content-between mb-2">
      <span class="form-label mb-0"><i class="bi bi-box-seam me-1"></i>Model family</span>
      <button class="btn btn-sm btn-outline-secondary" @click="emit('refresh')">
        <i class="bi bi-arrow-clockwise me-1"></i>Rescan server files
      </button>
    </div>

    <div class="btn-group w-100 mb-3" role="group">
      <button
        v-for="fam in families" :key="fam.id" type="button" class="btn"
        :class="form.family === fam.id ? 'btn-primary' : 'btn-outline-secondary'"
        @click="emit('set-family', fam.id)"
      >{{ fam.label }}</button>
      <span v-if="!families.length" class="text-secondary small">No model families reported by the server.</span>
    </div>

    <div v-if="currentFamily" class="mb-3">
      <label class="form-label small text-secondary mb-1">Variant</label>
      <select class="form-select mb-1" :value="form.recipe" @change="emit('set-variant', $event.target.value)">
        <option v-if="canUseCurrent" value="">Server current model</option>
        <option v-for="v in currentFamily.variants" :key="v.recipe" :value="v.recipe">{{ v.name }}</option>
      </select>
      <div v-if="variant?.description" class="form-text">{{ variant.description }}</div>
      <div v-else-if="canUseCurrent && !form.recipe" class="form-text">
        Uses whatever model is loaded on the server right now<span v-if="serverCurrent?.recipe"> ({{ serverCurrent.recipe }})</span>.
      </div>
      <div v-else-if="!currentFamily.variants.length" class="alert alert-warning py-2 small mb-0">
        The server reports no {{ currentFamily.label }} variants.
      </div>
    </div>

    <template v-if="variant">
      <div v-for="slot in variant.slots" :key="slot.id" class="mb-2">
        <label class="form-label small text-secondary mb-1">
          {{ slot.label || slot.id }} <span v-if="slot.required" class="text-danger">*</span>
        </label>
        <select v-model="form.components[slot.id]" class="form-select">
          <option value="">{{ slot.required ? '— select a file —' : '— none —' }}</option>
          <option v-for="f in filesForSlot(slot)" :key="f.id" :value="f.id">{{ f.name }}</option>
        </select>
        <div v-if="slotMissing(slot)" class="form-text text-warning">
          <i class="bi bi-exclamation-triangle me-1"></i>No files in <span class="mono-small">{{ (slot.categories || [slot.category]).join(', ') }}/</span> on the server — add files there, then Rescan.
        </div>
      </div>
      <div v-for="(g, gi) in groupUnsatisfied" :key="gi" class="alert alert-warning py-2 small">
        <i class="bi bi-exclamation-triangle me-1"></i>Select at least one of: {{ g.join(' / ') }}.
      </div>
    </template>
    <div v-else-if="catalog?.reachable" class="alert alert-warning py-2 small">
      Pick a variant above — or keep "Server current model" if one is loaded.
    </div>
    <div v-if="serverCurrent" class="form-text mb-3">
      Server current model: <span class="mono-small">{{ serverCurrent.state }}</span>
      <span v-if="serverCurrent.recipe"> · {{ serverCurrent.recipe }}</span>
    </div>

    <hr />

    <div class="d-flex align-items-center justify-content-between mb-2">
      <span class="form-label mb-0"><i class="bi bi-bookmark-star me-1"></i>Presets</span>
      <button class="btn btn-sm btn-primary" @click="emit('open-preset', null, 'create')">
        <i class="bi bi-plus-lg me-1"></i>Save current as preset
      </button>
    </div>
    <div class="form-text mb-2">A preset snapshots the model, prompts, LoRAs, size and sampling.</div>

    <div v-if="!presets.length" class="text-secondary small mb-2">No presets yet.</div>
    <div v-for="p in presets" :key="p.id" class="card mb-2">
      <div class="card-body py-2 px-3">
        <div class="d-flex justify-content-between align-items-start gap-2">
          <div class="min-w-0">
            <div class="fw-semibold text-truncate">{{ p.name }}</div>
            <div class="small text-secondary text-truncate">{{ metaLine(p.params) }}</div>
            <div class="small text-secondary text-truncate fst-italic">{{ p.params.prompt || '(no prompt)' }}</div>
          </div>
        </div>
        <div class="d-flex gap-1 mt-2 flex-wrap">
          <button class="btn btn-sm btn-primary" @click="emit('apply-preset', p.params)"><i class="bi bi-play-fill me-1"></i>Apply</button>
          <button class="btn btn-sm btn-outline-secondary" @click="emit('open-preset', p, 'view')"><i class="bi bi-eye me-1"></i>View / edit</button>
          <button class="btn btn-sm" :class="confirmDeleteId === p.id ? 'btn-danger' : 'btn-outline-danger'" @click="askDelete(p.id)">
            <i class="bi bi-trash me-1"></i>{{ confirmDeleteId === p.id ? 'Confirm delete?' : 'Delete' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
