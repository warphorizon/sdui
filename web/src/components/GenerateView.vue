<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api, FALLBACK_SAMPLERS, FALLBACK_SCHEDULERS, samplerIdFromDisplay, samplerLabel } from '../api.js'
import StagePane from './StagePane.vue'
import QueueStrip from './QueueStrip.vue'
import SettingsPane from './SettingsPane.vue'
import ModelPane from './ModelPane.vue'
import PresetDrawer from './PresetDrawer.vue'

const props = defineProps({ tick: Number, jobEvent: Object, applyRequest: Object, sessionStart: String, active: Boolean })
const emit = defineEmits(['reuse'])

const catalog = ref(null)
const catalogError = ref('')
const jobs = ref([])
const presets = ref([])
const selectedId = ref(null)
const rightTab = ref('generate')
const sideScrollRef = ref(null)
const tabScroll = { generate: 0, model: 0 }
// Both right-pane tabs stay mounted (v-show) so no field/local state is lost on
// switch; this keeps each tab's scroll position too.
function switchTab(tab) {
  if (tab === rightTab.value) return
  if (sideScrollRef.value) tabScroll[rightTab.value] = sideScrollRef.value.scrollTop
  rightTab.value = tab
  nextTick(() => {
    if (sideScrollRef.value) sideScrollRef.value.scrollTop = tabScroll[tab] || 0
  })
}
const toast = ref(null) // {msg, type, key}
let toastTimer = null

function showToast(msg, type = 'info') {
  toast.value = { msg, type, key: Date.now() }
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (toast.value = null), 6000)
}

const FAMILY_DEFAULTS = {
  sdxl: { sampler: 'dpm++2m', scheduler: 'karras', steps: 20, cfg: 5 },
  moss: { sampler: 'euler', scheduler: 'discrete', steps: 20, cfg: 3 },
}

const form = reactive({
  prompt: '', negative_prompt: '',
  family: 'moss', recipe: '', components: {}, loras: [],
  width: 1024, height: 1024, megapixels: 1, aspect: '1:1',
  sampler: 'euler', scheduler: 'discrete', steps: 20, cfg: 3,
  seed: -1, seed_random: true, clip_skip: -1,
})
let suppressVariantWatch = false
let savedSettings = null

const families = computed(() => catalog.value?.families || [])
const variant = computed(() => {
  for (const fam of families.value)
    for (const v of fam.variants) if (v.recipe === form.recipe) return v
  return null
})
const samplers = computed(() => catalog.value?.samplers?.length ? catalog.value.samplers : FALLBACK_SAMPLERS)
const schedulers = computed(() => catalog.value?.schedulers?.length ? catalog.value.schedulers : FALLBACK_SCHEDULERS)
const sizeMultiple = computed(() => variant.value?.size_multiple || 8)
const selectedJob = computed(() => jobs.value.find((j) => j.id === selectedId.value) || null)
// Queue strip is session-scoped: queued/running (always this session — older
// ones are marked failed at backend restart) plus completed images generated
// since the backend process started. Older sessions live in Gallery/History.
const stripJobs = computed(() => {
  const start = props.sessionStart ? new Date(props.sessionStart).getTime() : null
  return jobs.value.filter((j) => {
    if (j.status === 'queued' || j.status === 'running') return true
    if (j.status !== 'completed') return false
    if (!start) return true // health not known yet; show all briefly
    return new Date(j.created_at).getTime() >= start
  })
})
const completedJobs = computed(() => jobs.value.filter((j) => j.status === 'completed' && j.image_file))

function queuePosition(job) {
  if (!job || job.status !== 'queued') return null
  const q = jobs.value.filter((j) => j.status === 'queued').sort((a, b) => new Date(a.created_at) - new Date(b.created_at))
  const i = q.findIndex((j) => j.id === job.id)
  return i >= 0 ? i + 1 : null
}
const queueCount = computed(() => jobs.value.filter((j) => j.status === 'queued' || j.status === 'running').length)
const samplerLabelSafe = computed(() => samplerLabel(form.sampler))
const catalogLoras = computed(() => catalog.value?.loras || [])

function filesForSlot(v, slot) {
  if (!catalog.value || !v) return []
  const cats = slot.categories?.length ? slot.categories : [slot.category].filter(Boolean)
  return catalog.value.files.filter((f) => cats.includes(f.category))
}

function componentDefaults(v, current) {
  const out = {}
  const groupCovered = (group) => group.some((s) => current?.[s])
  for (const slot of v.slots) {
    const files = filesForSlot(v, slot)
    const saved = current?.[slot.id]
    if (saved && files.some((f) => f.id === saved)) { out[slot.id] = saved; continue }
    if (slot.required) { out[slot.id] = files[0]?.id || ''; continue }
    // optional: only auto-pick when a required_any group needs coverage
    const group = (v.required_any || []).find((g) => g.includes(slot.id))
    if (group && !groupCovered(group) && !out[group[0]] && files.length) { out[slot.id] = files[0].id; continue }
    out[slot.id] = saved && files.some((f) => f.id === saved) ? saved : ''
  }
  return out
}

function findVariantByRecipe(recipeId) {
  if (!recipeId) return null
  for (const fam of families.value)
    for (const v of fam.variants) if (v.recipe === recipeId) return v
  return null
}

function variantDefaultsFor(v) {
  let famId = 'sdxl'
  for (const f of families.value) if (f.variants.some((x) => x.recipe === v.recipe)) famId = f.id
  const fam = FAMILY_DEFAULTS[famId] || FAMILY_DEFAULTS.sdxl
  const d = v.defaults || {}
  return {
    steps: d.steps || fam.steps,
    cfg: d.cfg_scale ?? fam.cfg,
    sampler: d.sampling_method || fam.sampler,
    scheduler: d.scheduler || fam.scheduler,
    width: d.width, height: d.height,
  }
}

// Adopt the new variant's defaults ONLY for fields the user hasn't customized
// away from the previous variant's defaults. Tuned prompt/sampling/size values
// survive family/variant switches (e.g. going to the Model tab to pick a
// variant must not reset the Generate settings). With no previous variant
// (first selection), defaults apply fully.
function adoptVariantDefaults(oldV, newV) {
  const nd = variantDefaultsFor(newV)
  if (!oldV) {
    form.steps = nd.steps; form.cfg = nd.cfg; form.sampler = nd.sampler; form.scheduler = nd.scheduler
    if (nd.width && nd.height) {
      form.width = nd.width; form.height = nd.height
      form.aspect = nd.width === nd.height ? '1:1' : 'custom'
      form.megapixels = Math.round(((nd.width * nd.height) / 1e6) * 100) / 100
    }
    return
  }
  const od = variantDefaultsFor(oldV)
  if (form.steps == od.steps) form.steps = nd.steps
  if (form.cfg == od.cfg) form.cfg = nd.cfg
  if (form.sampler === od.sampler) form.sampler = nd.sampler
  if (form.scheduler === od.scheduler) form.scheduler = nd.scheduler
  if (od.width && nd.width && form.width === od.width && form.height === od.height) {
    form.width = nd.width; form.height = nd.height
    form.aspect = nd.width === nd.height ? '1:1' : 'custom'
    form.megapixels = Math.round(((nd.width * nd.height) / 1e6) * 100) / 100
  }
}

function setVariant(recipeId) {
  const oldV = variant.value
  suppressVariantWatch = true
  form.recipe = recipeId
  const v = variant.value
  if (v) {
    adoptVariantDefaults(oldV, v)
    form.components = componentDefaults(v, form.components)
  }
  queueMicrotask(() => (suppressVariantWatch = false))
}

function setFamily(f) {
  if (f === form.family) return // re-clicking the active family is a no-op
  form.family = f
  const fam = families.value.find((x) => x.id === f)
  if (fam?.variants[0]) setVariant(fam.variants[0].recipe)
}

watch(() => form.recipe, (id, oldId) => {
  if (suppressVariantWatch || !id) return
  const v = findVariantByRecipe(id)
  if (v) {
    adoptVariantDefaults(findVariantByRecipe(oldId), v)
    form.components = componentDefaults(v, form.components)
  }
})

function reconcileWithCatalog() {
  if (!catalog.value) return
  const fam = families.value.find((f) => f.id === form.family) || families.value[0]
  if (!fam) return
  form.family = fam.id
  const v = fam.variants.find((x) => x.recipe === form.recipe) || fam.variants[0]
  if (v) {
    suppressVariantWatch = true
    form.recipe = v.recipe
    // keep saved component choices where still valid; repair the rest
    form.components = componentDefaults(v, form.components)
    queueMicrotask(() => (suppressVariantWatch = false))
  }
}

async function loadCatalog(refresh = false) {
  try {
    const c = await api.catalog(refresh)
    catalog.value = c
    catalogError.value = c.reachable ? '' : (c.error || 'sd.cpp server unreachable')
    reconcileWithCatalog()
  } catch (e) {
    catalogError.value = e.message
  }
}

async function loadSettings() {
  try {
    const s = await api.getSettings()
    if (s && Object.keys(s).length) {
      savedSettings = s
      Object.assign(form, s)
      if (s.seed === -1 || s.seed_random) { form.seed_random = true; form.seed = -1 }
      else form.seed_random = false
    }
  } catch { /* fresh start */ }
}

// NOTE: only backend JobParams keys may be emitted here — the API decodes
// strictly (unknown fields are rejected). UI-only state (e.g. seed_random)
// must not leak in; random seed is encoded as seed: -1.
function serializeForm() {
  return JSON.parse(JSON.stringify({
    prompt: form.prompt, negative_prompt: form.negative_prompt,
    family: form.family, recipe: form.recipe, components: form.components, loras: form.loras,
    width: form.width, height: form.height, megapixels: form.megapixels, aspect: form.aspect,
    sampler: form.sampler, scheduler: form.scheduler, steps: form.steps, cfg: form.cfg,
    seed: form.seed_random ? -1 : form.seed, clip_skip: form.clip_skip,
  }))
}

let saveTimer = null
watch(form, () => {
  clearTimeout(saveTimer)
  saveTimer = setTimeout(() => api.putSettings(serializeForm()).catch(() => {}), 600)
}, { deep: true })

// ---- jobs ---------------------------------------------------------------

async function fetchJobs() {
  try {
    const d = await api.jobs('?limit=300')
    jobs.value = d.jobs || []
    if (!selectedJob.value) {
      const running = jobs.value.find((j) => j.status === 'running')
      const latestDone = jobs.value.find((j) => j.status === 'completed')
      selectedId.value = (running || latestDone || jobs.value[0])?.id || null
    }
  } catch { /* backend momentarily unavailable */ }
}

function upsertJob(job) {
  const i = jobs.value.findIndex((j) => j.id === job.id)
  if (i >= 0) jobs.value[i] = job
  else jobs.value.unshift(job)
  jobs.value.sort((a, b) => new Date(b.created_at) - new Date(a.created_at))
}

watch(() => props.jobEvent, (e) => { if (e?.job) upsertJob(e.job) })

function selectJob(job) { selectedId.value = job.id }

async function cancelJob(id) {
  try {
    const j = await api.cancelJob(id)
    upsertJob(j)
    if (j.status === 'cancelled') showToast('Job cancelled', 'success')
  } catch (e) { showToast(e.message, 'danger') }
}

async function deleteCurrent(id) {
  try {
    await api.deleteJob(id)
    jobs.value = jobs.value.filter((j) => j.id !== id)
    selectedId.value = jobs.value.find((j) => j.status === 'completed')?.id || jobs.value[0]?.id || null
    showToast('Deleted', 'success')
  } catch (e) { showToast(e.message, 'danger') }
}

async function enqueue() {
  const payload = serializeForm()
  try {
    const j = await api.createJob(payload)
    upsertJob(j)
    selectedId.value = j.id
    showToast('Queued — generation will start shortly', 'success')
  } catch (e) { showToast(e.message, 'danger') }
}

// ---- presets ------------------------------------------------------------

async function fetchPresets() {
  try { presets.value = (await api.presets()).presets || [] } catch { presets.value = [] }
}

const drawer = reactive({ open: false, mode: 'view', presetId: null, name: '', params: null })

function openPreset(preset, mode) {
  drawer.presetId = preset?.id || null
  drawer.mode = mode
  drawer.name = preset?.name || ''
  drawer.params = JSON.parse(JSON.stringify(preset?.params || serializeForm()))
  drawer.open = true
}

function applyParams(p) {
  suppressVariantWatch = true
  const fam = families.value.find((f) => f.id === p.family)
  if (fam) form.family = fam.id
  const v = fam?.variants.find((x) => x.recipe === p.recipe)
  form.recipe = v ? p.recipe : (fam?.variants[0]?.recipe || '')
  form.prompt = p.prompt || ''
  form.negative_prompt = p.negative_prompt || ''
  form.loras = JSON.parse(JSON.stringify(p.loras || []))
  form.width = p.width || 1024; form.height = p.height || 1024
  form.megapixels = p.megapixels || Math.round(((form.width * form.height) / 1e6) * 100) / 100
  form.aspect = p.aspect || (form.width === form.height ? '1:1' : 'custom')
  form.sampler = samplerIdFromDisplay(p.sampler, samplers.value) || form.sampler
  form.scheduler = p.scheduler || form.scheduler
  form.steps = p.steps || form.steps
  form.cfg = p.cfg ?? form.cfg
  if (p.seed === -1 || p.seed == null) { form.seed_random = true; form.seed = -1 }
  else { form.seed_random = false; form.seed = p.seed }
  form.clip_skip = p.clip_skip ?? -1
  // components: keep preset choices where the variant still offers them
  const vv = variant.value
  form.components = vv ? componentDefaults(vv, p.components || {}) : (p.components || {})
  // componentDefaults may invent required files the preset didn't have — restore preset blanks for optionals first
  if (vv && p.components) {
    for (const slot of vv.slots) if (!(slot.id in p.components)) form.components[slot.id] = form.components[slot.id] || ''
    for (const slot of vv.slots) if (p.components[slot.id] === '') form.components[slot.id] = ''
  }
  queueMicrotask(() => (suppressVariantWatch = false))
  showToast('Settings applied', 'success')
}

async function savePreset({ name, params, mode, id }) {
  try {
    if (mode === 'create') await api.createPreset({ name, params })
    else await api.updatePreset(id, { name, params })
    await fetchPresets()
    drawer.open = false
    showToast(mode === 'create' ? 'Preset saved' : 'Preset updated', 'success')
  } catch (e) { showToast(e.message, 'danger') }
}

async function deletePreset(id) {
  try {
    await api.deletePreset(id)
    await fetchPresets()
    drawer.open = false
    showToast('Preset deleted', 'success')
  } catch (e) { showToast(e.message, 'danger') }
}

// reuse (gallery/history/lightbox)
watch(() => props.applyRequest, (r) => {
  if (!r?.params) return
  applyParams(r.params)
  rightTab.value = 'generate'
  fetchJobs()
}, { deep: true })

// ←/→ step the stage selection through the queue strip, mirroring thumb
// clicks. The strip is newest-first (leftmost = latest), so ArrowRight moves
// to the next older thumb on the right and ArrowLeft back to the newer one;
// clamped at both ends, like the Lightbox arrows.
function stepSelection(dir) {
  const list = stripJobs.value
  if (!list.length) return
  const i = list.findIndex((j) => j.id === selectedId.value)
  const nextIndex = i < 0
    ? (dir > 0 ? 0 : list.length - 1)
    : Math.min(list.length - 1, Math.max(0, i + dir))
  selectedId.value = list[nextIndex].id
}

function onArrowKey(e) {
  if (!props.active) return // top-level views are v-show (always mounted); only Generate owns ←/→
  if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight') return
  if (e.altKey || e.ctrlKey || e.metaKey) return
  if (drawer.open) return
  if (document.querySelector('.lightbox')) return // Lightbox handles arrows itself while open
  const t = e.target
  if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName || ''))) return // prompt editing, sliders, steppers keep native arrows
  e.preventDefault()
  stepSelection(e.key === 'ArrowRight' ? 1 : -1)
}

let pollTimer = null
onMounted(async () => {
  window.addEventListener('keydown', onArrowKey)
  await loadSettings()
  await loadCatalog()
  await fetchJobs()
  await fetchPresets()
  pollTimer = setInterval(fetchJobs, 3000)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onArrowKey)
  clearInterval(pollTimer); clearTimeout(saveTimer)
})

defineExpose({ applyParams })
</script>

<template>
  <div class="gen-layout">
    <div class="stage-col">
      <StagePane
        :job="selectedJob"
        :completed-jobs="completedJobs"
        :queue-position="queuePosition(selectedJob)"
        @cancel="cancelJob"
        @delete="deleteCurrent"
        @reuse="emit('reuse', $event)"
      />
      <QueueStrip :jobs="stripJobs" :selected-id="selectedId" @select="selectJob" @cancel="cancelJob" />
    </div>

    <aside class="side-col">
      <ul class="nav nav-tabs px-2 pt-2">
        <li class="nav-item">
          <button class="nav-link" :class="{ active: rightTab === 'generate' }" @click="switchTab('generate')">
            <i class="bi bi-sliders me-1"></i>Generate settings
          </button>
        </li>
        <li class="nav-item">
          <button class="nav-link" :class="{ active: rightTab === 'model' }" @click="switchTab('model')">
            <i class="bi bi-box-seam me-1"></i>Model &amp; presets
          </button>
        </li>
      </ul>

      <div ref="sideScrollRef" class="side-scroll">
        <div v-if="catalogError && !catalog?.reachable" class="alert alert-warning py-2 small" role="alert">
          <i class="bi bi-exclamation-triangle me-1"></i>{{ catalogError }}
          <button class="btn btn-sm btn-outline-warning ms-2" @click="loadCatalog(true)">
            <i class="bi bi-arrow-clockwise me-1"></i>Retry
          </button>
        </div>
        <SettingsPane
          v-show="rightTab === 'generate'"
          :form="form" :variant="variant" :samplers="samplers" :schedulers="schedulers" :size-multiple="sizeMultiple"
          :catalog-loras="catalogLoras"
        />
        <ModelPane
          v-show="rightTab === 'model'"
          :form="form" :catalog="catalog" :variant="variant" :presets="presets"
          @set-family="setFamily"
          @set-variant="setVariant"
          @refresh="loadCatalog(true)"
          @open-preset="openPreset"
          @apply-preset="applyParams"
          @delete-preset="deletePreset"
        />
      </div>

      <div class="side-foot">
        <button class="btn btn-primary btn-lg w-100 rounded-pill shadow" @click="enqueue">
          <i class="bi bi-magic me-2"></i>Generate / Queue
          <span v-if="queueCount" class="badge text-bg-light ms-2">{{ queueCount }} in queue</span>
        </button>
        <div class="small text-secondary text-center mt-1">
          {{ variant ? variant.name : 'no model selected' }} · {{ form.width }}×{{ form.height }} · {{ samplerLabelSafe }}
        </div>
      </div>
    </aside>

    <PresetDrawer
      :open="drawer.open" :mode="drawer.mode" :preset-id="drawer.presetId" :name="drawer.name"
      :params="drawer.params" :catalog="catalog" :samplers="samplers" :schedulers="schedulers"
      @close="drawer.open = false"
      @save="savePreset"
      @apply="applyParams"
      @delete="deletePreset"
    />

    <div v-if="toast" :key="toast.key" class="position-fixed top-0 start-50 translate-middle-x mt-3 toast-host" role="alert">
      <div class="alert mb-0 shadow" :class="`alert-${toast.type}`">
        <i class="bi me-2" :class="toast.type === 'danger' ? 'bi-exclamation-octagon' : 'bi-check-circle'"></i>{{ toast.msg }}
        <button class="btn-close ms-2" @click="toast = null"></button>
      </div>
    </div>
  </div>
</template>
