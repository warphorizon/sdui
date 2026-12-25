<script setup>
import { onBeforeUnmount, onMounted, ref } from 'vue'
import GenerateView from './components/GenerateView.vue'
import GalleryView from './components/GalleryView.vue'
import HistoryView from './components/HistoryView.vue'
import { api, connectEvents } from './api.js'

const view = ref('generate')
const serverOk = ref(null) // null unknown, true reachable, false offline
const serverUrl = ref('')
const sessionStart = ref(null) // backend process boot time; queue strip is scoped to it
const tick = ref(0)
const jobEvent = ref(null) // {job, nonce}
const applyRequest = ref(null) // {params, nonce} — reuse-settings from gallery/history/lightbox

let es = null
let healthTimer = null

async function ping() {
  try {
    const h = await api.health()
    serverOk.value = !!h.sdcpp_reachable
    serverUrl.value = h.sdcpp_base_url || ''
    if (h.started_at) sessionStart.value = h.started_at
  } catch {
    serverOk.value = false
  }
}

function onReuse(params) {
  applyRequest.value = { params, nonce: Date.now() }
  view.value = 'generate'
}

onMounted(() => {
  ping()
  healthTimer = setInterval(ping, 10000)
  es = connectEvents({
    onJob: (job) => { jobEvent.value = { job, nonce: Date.now() }; tick.value++ },
    onDeleted: () => { tick.value++ },
    onTick: () => {},
  })
})
onBeforeUnmount(() => {
  clearInterval(healthTimer)
  es?.close()
})
</script>

<template>
  <div class="app-shell">
    <header class="navbar navbar-expand bg-body-tertiary border-bottom px-3 py-1">
      <span class="navbar-brand d-flex align-items-center gap-2 mb-0">
        <i class="bi bi-images text-primary"></i> sdui
      </span>
      <nav class="nav nav-pills ms-2">
        <button class="nav-link py-1" :class="{ active: view === 'generate' }" @click="view = 'generate'">
          <i class="bi bi-play-circle me-1"></i>Generate
        </button>
        <button class="nav-link py-1" :class="{ active: view === 'gallery' }" @click="view = 'gallery'">
          <i class="bi bi-grid-3x3-gap me-1"></i>Gallery
        </button>
        <button class="nav-link py-1" :class="{ active: view === 'history' }" @click="view = 'history'">
          <i class="bi bi-clock-history me-1"></i>History
        </button>
      </nav>
      <span class="ms-auto d-flex align-items-center gap-2 small">
        <span class="text-secondary d-none d-md-inline mono-small">{{ serverUrl }}</span>
        <span v-if="serverOk === null" class="badge text-bg-secondary">sd.cpp …</span>
        <span v-else-if="serverOk" class="badge text-bg-success"><i class="bi bi-check-circle me-1"></i>sd.cpp online</span>
        <span v-else class="badge text-bg-danger" title="sd.cpp server unreachable — gallery/history/presets still work">
          <i class="bi bi-exclamation-circle me-1"></i>sd.cpp offline
        </span>
      </span>
    </header>
    <main class="app-main">
      <div v-show="view === 'generate'" class="view-fill">
        <GenerateView :active="view === 'generate'" :tick="tick" :job-event="jobEvent" :apply-request="applyRequest" :session-start="sessionStart" @reuse="onReuse" />
      </div>
      <div v-show="view === 'gallery'" class="view-fill flex-column" style="overflow-y:auto">
        <GalleryView :active="view === 'gallery'" @reuse="onReuse" />
      </div>
      <div v-show="view === 'history'" class="view-fill flex-column" style="overflow-y:auto">
        <HistoryView :active="view === 'history'" @reuse="onReuse" />
      </div>
    </main>
  </div>
</template>
