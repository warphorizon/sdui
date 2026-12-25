<script setup>
import { computed } from 'vue'

const props = defineProps({
  form: Object, // {width,height,megapixels,aspect} mutated in place
  sizeMultiple: { type: Number, default: 8 },
})

const VERTICAL = [
  { label: '9:16', w: 9, h: 16 }, { label: '2:3', w: 2, h: 3 },
  { label: '3:4', w: 3, h: 4 }, { label: '4:5', w: 4, h: 5 },
]
const HORIZONTAL = [
  { label: '1:1', w: 1, h: 1 }, { label: '4:3', w: 4, h: 3 },
  { label: '3:2', w: 3, h: 2 }, { label: '16:9', w: 16, h: 9 }, { label: '21:9', w: 21, h: 9 },
]
const ALL_RATIOS = [...VERTICAL, ...HORIZONTAL]

function snap(v, m) {
  return Math.max(m, Math.round(v / m) * m)
}
function effectiveMP(w = props.form.width, h = props.form.height) {
  return Math.round(((w * h) / 1e6) * 100) / 100
}
function syncMP() {
  props.form.megapixels = effectiveMP()
}
// The tile ratio currently selected, or null for "custom" (no tile active).
function selectedRatio() {
  return ALL_RATIOS.find((r) => r.label === props.form.aspect) || null
}
const isCustom = computed(() => !selectedRatio())

function dimsFor(mp, rw, rh) {
  const total = mp * 1e6
  const wRaw = Math.sqrt((total * rw) / rh)
  const hRaw = wRaw * (rh / rw)
  return { w: snap(wRaw, props.sizeMultiple), h: snap(hRaw, props.sizeMultiple) }
}

function pickAspect(r) {
  props.form.aspect = r.label
  const mp = props.form.megapixels && props.form.megapixels > 0 ? props.form.megapixels : effectiveMP() || 1
  const { w, h } = dimsFor(mp, r.w, r.h)
  props.form.width = w
  props.form.height = h
  syncMP()
}

// Megapixels free-text box: recompute both dimensions for the current ratio
// (or the current W:H proportions when the ratio is custom).
function onMPInput(ev) {
  const mp = Number(ev.target.value)
  if (!Number.isFinite(mp) || mp <= 0) return
  const clamped = Math.min(16, Math.max(0.01, mp))
  const r = selectedRatio() || { w: props.form.width || 1, h: props.form.height || 1 }
  const { w, h } = dimsFor(clamped, r.w, r.h)
  props.form.width = w
  props.form.height = h
  syncMP()
  ev.target.value = props.form.megapixels
}

// Manual W/H editing: with a tile ratio selected, the other dimension follows
// the ratio and the megapixel field resyncs. With a custom ratio, dimensions
// stay independent and only the megapixel field resyncs.
function onDimInput(which, ev) {
  const v = Number(ev.target.value)
  if (!Number.isFinite(v) || v <= 0) return
  if (which === 'w') props.form.width = Math.round(v)
  else props.form.height = Math.round(v)
  const r = selectedRatio()
  if (r) {
    if (which === 'w') props.form.height = snap(props.form.width * (r.h / r.w), props.sizeMultiple)
    else props.form.width = snap(props.form.height * (r.w / r.h), props.sizeMultiple)
  }
  syncMP()
}

function shapeStyle(r) {
  const max = 22
  const scale = Math.min(max / r.w, max / r.h)
  return { width: `${Math.max(6, Math.round(r.w * scale))}px`, height: `${Math.max(6, Math.round(r.h * scale))}px` }
}
</script>

<template>
  <div>
    <div class="small text-secondary mb-1"><i class="bi bi-phone-portrait me-1"></i>Vertical</div>
    <div class="aspect-row mb-2">
      <button v-for="r in VERTICAL" :key="r.label" type="button" class="aspect-tile" :class="{ active: form.aspect === r.label }" @click="pickAspect(r)">
        <span class="shape" :style="shapeStyle(r)"></span>{{ r.label }}
      </button>
      <span style="flex:1 1 0"></span>
    </div>
    <div class="small text-secondary mb-1"><i class="bi bi-phone-landscape me-1"></i>Horizontal</div>
    <div class="aspect-row mb-2">
      <button v-for="r in HORIZONTAL" :key="r.label" type="button" class="aspect-tile" :class="{ active: form.aspect === r.label }" @click="pickAspect(r)">
        <span class="shape" :style="shapeStyle(r)"></span>{{ r.label }}
      </button>
    </div>

    <div class="d-flex align-items-end gap-2">
      <div class="flex-grow-1">
        <label class="form-label small text-secondary mb-1">Megapixels</label>
        <input
          type="number" class="form-control" min="0.01" max="16" step="0.05"
          :value="form.megapixels"
          @change="onMPInput"
        />
      </div>
      <span class="text-secondary pb-2">·</span>
      <div class="flex-grow-1">
        <label class="form-label small text-secondary mb-1">Width</label>
        <input
          type="number" class="form-control" min="64" max="4096" :step="sizeMultiple"
          :value="form.width"
          @input="onDimInput('w', $event)"
          @change="onDimInput('w', $event)"
        />
      </div>
      <span class="text-secondary pb-2">×</span>
      <div class="flex-grow-1">
        <label class="form-label small text-secondary mb-1">Height</label>
        <input
          type="number" class="form-control" min="64" max="4096" :step="sizeMultiple"
          :value="form.height"
          @input="onDimInput('h', $event)"
          @change="onDimInput('h', $event)"
        />
      </div>
    </div>
    <div class="form-text">
      Editing width or height keeps the selected aspect ratio.
      <span v-if="isCustom" class="text-warning">Custom ratio — dimensions are independent.</span>
      Sizes snap to {{ sizeMultiple }}px steps for this model.
    </div>
  </div>
</template>
