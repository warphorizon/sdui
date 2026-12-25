<script setup>
import { computed, ref, watch } from 'vue'
import { samplerLabel } from '../api.js'

const props = defineProps({
  open: Boolean,
  mode: { type: String, default: 'view' }, // create | view | edit
  presetId: String,
  name: String,
  params: Object,
  catalog: Object,
  samplers: Array,
  schedulers: Array,
})
const emit = defineEmits(['close', 'save', 'apply', 'delete'])

const localName = ref('')
const confirmDelete = ref(false)
const localMode = ref(props.mode)
const editing = computed(() => localMode.value !== 'view')

watch(() => [props.open, props.name, props.mode], () => {
  localName.value = props.name || ''
  confirmDelete.value = false
  localMode.value = props.mode
}, { immediate: true })

const families = computed(() => props.catalog?.families || [])
const variant = computed(() => {
  for (const fam of families.value)
    for (const v of fam.variants) if (v.recipe === props.params?.recipe) return v
  return null
})
function filesForSlot(slot) {
  const cats = slot.categories?.length ? slot.categories : [slot.category].filter(Boolean)
  return (props.catalog?.files || []).filter((f) => cats.includes(f.category))
}
function setFamily(fid) {
  if (!props.params) return
  props.params.family = fid
  const fam = families.value.find((f) => f.id === fid)
  if (fam?.variants[0]) {
    props.params.recipe = fam.variants[0].recipe
    props.params.components = {}
  }
}
function setWeight(i, v) {
  const n = Math.round(Number(v) * 10) / 10
  if (!Number.isNaN(n) && props.params.loras[i]) props.params.loras[i].multiplier = Math.min(3, Math.max(-2, n))
}
function save() {
  emit('save', { name: localName.value.trim(), params: props.params, mode: localMode.value, id: props.presetId })
}
</script>

<template>
  <div v-if="open">
    <div class="drawer-backdrop" @click="emit('close')"></div>
    <aside class="drawer" role="dialog" aria-modal="true">
      <div class="d-flex align-items-center justify-content-between px-3 py-2 border-bottom">
        <strong>
          <i class="bi me-2" :class="localMode === 'create' ? 'bi-bookmark-plus' : localMode === 'edit' ? 'bi-pencil-square' : 'bi-bookmark-star'"></i>
          {{ localMode === 'create' ? 'New preset' : localMode === 'edit' ? 'Edit preset' : 'Preset' }}
        </strong>
        <button class="btn-close btn-close-white" @click="emit('close')"></button>
      </div>

      <div class="drawer-body" v-if="params">
        <div class="mb-3">
          <label class="form-label small text-secondary">Name</label>
          <input v-model="localName" class="form-control" :disabled="!editing" placeholder="My favourite look" />
        </div>

        <div class="mb-3">
          <label class="form-label small text-secondary">Positive prompt</label>
          <textarea v-model="params.prompt" class="form-control" rows="3" :disabled="!editing"></textarea>
        </div>
        <div class="mb-3">
          <label class="form-label small text-secondary">Negative prompt</label>
          <textarea v-model="params.negative_prompt" class="form-control" rows="2" :disabled="!editing"></textarea>
        </div>

        <div class="row g-2 mb-3">
          <div class="col-6">
            <label class="form-label small text-secondary">Family</label>
            <select class="form-select" :value="params.family" :disabled="!editing" @change="setFamily($event.target.value)">
              <option v-for="f in families" :key="f.id" :value="f.id">{{ f.label }}</option>
              <option v-if="!params.family" value="">server current</option>
            </select>
          </div>
          <div class="col-6">
            <label class="form-label small text-secondary">Variant</label>
            <select v-model="params.recipe" class="form-select" :disabled="!editing">
              <option v-for="v in (families.find(f => f.id === params.family)?.variants || [])" :key="v.recipe" :value="v.recipe">{{ v.name }}</option>
            </select>
          </div>
        </div>

        <template v-if="variant">
          <div v-for="slot in variant.slots" :key="slot.id" class="mb-2">
            <label class="form-label small text-secondary">{{ slot.label || slot.id }} <span v-if="slot.required" class="text-danger">*</span></label>
            <select v-model="params.components[slot.id]" class="form-select" :disabled="!editing">
              <option value="">— none —</option>
              <option v-for="f in filesForSlot(slot)" :key="f.id" :value="f.id">{{ f.name }}</option>
            </select>
          </div>
        </template>

        <div v-if="params.loras?.length" class="mb-3">
          <label class="form-label small text-secondary">LoRAs</label>
          <div v-for="(l, i) in params.loras" :key="i" class="d-flex align-items-center gap-2 mb-1">
            <span class="small flex-grow-1 text-truncate">{{ l.name || l.path }}</span>
            <input
              type="number" class="form-control form-control-sm text-center" style="width:78px"
              min="-2" max="3" step="0.1" :value="Number(l.multiplier).toFixed(1)" :disabled="!editing"
              @change="setWeight(i, $event.target.value)"
            />
            <button v-if="editing" class="btn btn-sm btn-outline-danger" @click="params.loras.splice(i, 1)"><i class="bi bi-x-lg"></i></button>
          </div>
        </div>

        <div class="row g-2 mb-3">
          <div class="col-4">
            <label class="form-label small text-secondary">Width</label>
            <input v-model.number="params.width" type="number" class="form-control" :disabled="!editing" />
          </div>
          <div class="col-4">
            <label class="form-label small text-secondary">Height</label>
            <input v-model.number="params.height" type="number" class="form-control" :disabled="!editing" />
          </div>
          <div class="col-4">
            <label class="form-label small text-secondary">Aspect</label>
            <input v-model="params.aspect" class="form-control" :disabled="!editing" placeholder="3:4" />
          </div>
        </div>

        <div class="row g-2 mb-3">
          <div class="col-6">
            <label class="form-label small text-secondary">Sampler</label>
            <select v-model="params.sampler" class="form-select" :disabled="!editing">
              <option v-for="s in samplers" :key="s" :value="s">{{ samplerLabel(s) }}</option>
            </select>
          </div>
          <div class="col-6">
            <label class="form-label small text-secondary">Scheduler</label>
            <select v-model="params.scheduler" class="form-select" :disabled="!editing">
              <option v-for="s in schedulers" :key="s" :value="s">{{ s }}</option>
            </select>
          </div>
        </div>

        <div class="row g-2 mb-3">
          <div class="col-4">
            <label class="form-label small text-secondary">Steps</label>
            <input v-model.number="params.steps" type="number" class="form-control" min="1" max="200" :disabled="!editing" />
          </div>
          <div class="col-4">
            <label class="form-label small text-secondary">CFG</label>
            <input v-model.number="params.cfg" type="number" class="form-control" step="0.1" :disabled="!editing" />
          </div>
          <div class="col-4">
            <label class="form-label small text-secondary">Seed</label>
            <input v-model.number="params.seed" type="number" class="form-control" :disabled="!editing" />
          </div>
        </div>
        <div v-if="variant?.clip_skip" class="mb-3">
          <label class="form-label small text-secondary">Clip skip</label>
          <select v-model.number="params.clip_skip" class="form-select" :disabled="!editing">
            <option :value="-1">off</option><option :value="1">1</option><option :value="2">2</option>
            <option :value="3">3</option><option :value="4">4</option>
          </select>
        </div>
      </div>

      <div class="drawer-foot">
        <button class="btn btn-primary" @click="emit('apply', params)"><i class="bi bi-play-fill me-1"></i>Apply preset</button>
        <template v-if="editing">
          <button class="btn btn-success" :disabled="!localName.trim()" @click="save">
            <i class="bi bi-check-lg me-1"></i>{{ localMode === 'create' ? 'Save preset' : 'Save changes' }}
          </button>
        </template>
        <button v-else class="btn btn-outline-primary" @click="localMode = 'edit'" title="Switch to editing">
          <i class="bi bi-pencil me-1"></i>Edit
        </button>
        <button v-if="presetId" class="btn" :class="confirmDelete ? 'btn-danger' : 'btn-outline-danger'" @click="confirmDelete ? emit('delete', presetId) : (confirmDelete = true)">
          <i class="bi bi-trash me-1"></i>{{ confirmDelete ? 'Confirm delete?' : 'Delete' }}
        </button>
        <button class="btn btn-outline-secondary ms-auto" @click="emit('close')">Close</button>
      </div>
    </aside>
  </div>
</template>
