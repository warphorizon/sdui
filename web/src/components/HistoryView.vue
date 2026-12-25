<script setup>
import { onMounted, ref, watch } from 'vue'
import { api, samplerLabel } from '../api.js'
import { fmtDate, fmtSeed } from '../lib/format.js'

const props = defineProps({ active: Boolean })
const emit = defineEmits(['reuse'])

const jobs = ref([])
const total = ref(0)
const error = ref('')
const filter = ref('')
const confirmDeleteId = ref(null)

const STATUS_CLASS = {
  queued: 'text-bg-secondary', running: 'text-bg-primary', completed: 'text-bg-success',
  failed: 'text-bg-danger', cancelled: 'text-bg-warning',
}

async function load() {
  error.value = ''
  try {
    const q = filter.value ? `?limit=300&status=${filter.value}` : '?limit=300'
    const d = await api.jobs(q)
    jobs.value = d.jobs || []
    total.value = d.total ?? jobs.value.length
  } catch (e) { error.value = e.message }
}

watch(() => props.active, (a) => { if (a) load() })
watch(filter, load)
onMounted(load)

async function cancel(id) {
  try { await api.cancelJob(id); load() } catch (e) { error.value = e.message }
}
async function retry(id) {
  try { await api.retryJob(id); load() } catch (e) { error.value = e.message }
}
function askDelete(id) {
  if (confirmDeleteId.value === id) {
    api.deleteJob(id).then(load).catch((e) => (error.value = e.message))
    confirmDeleteId.value = null
  } else {
    confirmDeleteId.value = id
    setTimeout(() => { if (confirmDeleteId.value === id) confirmDeleteId.value = null }, 4000)
  }
}
function viewImage(id) { window.open(`/api/images/${id}/file`, '_blank') }
</script>

<template>
  <div class="p-3">
    <div class="d-flex align-items-center gap-2 mb-3 flex-wrap">
      <h5 class="mb-0"><i class="bi bi-clock-history me-2"></i>History</h5>
      <span class="text-secondary small">{{ total }} job{{ total === 1 ? '' : 's' }}</span>
      <select v-model="filter" class="form-select form-select-sm" style="width:auto">
        <option value="">all statuses</option>
        <option value="queued">queued</option>
        <option value="running">running</option>
        <option value="completed">completed</option>
        <option value="failed">failed</option>
        <option value="cancelled">cancelled</option>
      </select>
      <button class="btn btn-sm btn-outline-secondary ms-auto" @click="load"><i class="bi bi-arrow-clockwise me-1"></i>Refresh</button>
    </div>

    <div v-if="error" class="alert alert-danger py-2 small">{{ error }}</div>
    <div v-if="!jobs.length" class="text-center text-secondary py-5">
      <i class="bi bi-clock-history" style="font-size:2.4rem"></i>
      <p class="mt-2 mb-0">No jobs yet.</p>
    </div>

    <div v-else class="table-responsive">
      <table class="table table-sm align-middle">
        <thead>
          <tr>
            <th style="width:110px">Status</th><th style="width:150px">When</th><th>Prompt</th>
            <th style="width:280px">Sampling</th><th style="width:170px">Model</th><th style="width:230px" class="text-end">Actions</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="j in jobs" :key="j.id">
            <td><span class="badge" :class="STATUS_CLASS[j.status] || 'text-bg-secondary'">{{ j.status }}</span></td>
            <td class="small text-secondary">{{ fmtDate(j.created_at) }}</td>
            <td class="small">
              <div class="text-truncate" style="max-width:340px" :title="j.params.prompt">{{ j.params.prompt }}</div>
              <div v-if="j.error" class="text-danger text-truncate" style="max-width:340px" :title="j.error">{{ j.error }}</div>
              <div v-else-if="j.status === 'running'" class="text-secondary">{{ j.stage || '' }} {{ j.detail || '' }}</div>
            </td>
            <td class="small mono-small">
              {{ samplerLabel(j.params.sampler) }} · {{ j.params.scheduler || '—' }}<br>
              {{ j.params.steps }} steps · cfg {{ j.params.cfg }} · seed {{ fmtSeed(j.params.seed, j.resolved_seed) }}<br>
              {{ j.params.width }}×{{ j.params.height }}
              <span v-if="j.params.loras?.length"> · {{ j.params.loras.length }} LoRA{{ j.params.loras.length > 1 ? 's' : '' }}</span>
            </td>
            <td class="small text-truncate" style="max-width:170px" :title="j.model_name || j.params.recipe || ''">
              {{ j.model_name || j.params.recipe || j.params.family || 'server current' }}
            </td>
            <td class="text-end text-nowrap">
              <button v-if="j.status === 'completed'" class="btn btn-sm btn-outline-primary me-1" title="Open image" @click="viewImage(j.id)"><i class="bi bi-image"></i></button>
              <button v-if="j.status === 'queued' || j.status === 'running'" class="btn btn-sm btn-outline-danger me-1" title="Cancel" @click="cancel(j.id)"><i class="bi bi-x-circle"></i></button>
              <button v-if="['failed', 'cancelled', 'completed'].includes(j.status)" class="btn btn-sm btn-outline-secondary me-1" title="Retry with these settings" @click="retry(j.id)"><i class="bi bi-arrow-repeat"></i></button>
              <button class="btn btn-sm btn-outline-secondary me-1" title="Reuse settings in Generate" @click="emit('reuse', j.params)"><i class="bi bi-sliders"></i></button>
              <button
                v-if="!['queued', 'running'].includes(j.status)" class="btn btn-sm"
                :class="confirmDeleteId === j.id ? 'btn-danger' : 'btn-outline-danger'"
                @click="askDelete(j.id)"
              >{{ confirmDeleteId === j.id ? 'Sure?' : '✕' }}</button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
