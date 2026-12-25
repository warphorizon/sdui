<script setup>
import { onMounted, ref, watch } from 'vue'
import { api } from '../api.js'
import Lightbox from './Lightbox.vue'

const props = defineProps({ active: Boolean })
const emit = defineEmits(['reuse'])

const images = ref([])
const total = ref(0)
const error = ref('')
const loading = ref(false)
const openIndex = ref(null)

async function load() {
  loading.value = true
  error.value = ''
  try {
    const d = await api.images('?limit=500')
    images.value = d.images || []
    total.value = d.total ?? images.value.length
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}

watch(() => props.active, (a) => { if (a) load() })
onMounted(load)

async function onDeleted(id) {
  try { await api.deleteImage(id) } catch { /* reload anyway */ }
  openIndex.value = null
  load()
}
</script>

<template>
  <div class="p-3">
    <div class="d-flex align-items-center gap-2 mb-3">
      <h5 class="mb-0"><i class="bi bi-grid-3x3-gap me-2"></i>Gallery</h5>
      <span class="text-secondary small">{{ total }} image{{ total === 1 ? '' : 's' }}, newest first</span>
      <button class="btn btn-sm btn-outline-secondary ms-auto" @click="load" :disabled="loading">
        <i class="bi bi-arrow-clockwise me-1"></i>Refresh
      </button>
    </div>

    <div v-if="error" class="alert alert-danger py-2 small">{{ error }}</div>
    <div v-if="loading && !images.length" class="text-secondary"><span class="spinner-border spinner-border-sm me-2"></span>Loading…</div>
    <div v-else-if="!images.length" class="text-center text-secondary py-5">
      <i class="bi bi-images" style="font-size:2.4rem"></i>
      <p class="mt-2 mb-0">No generated images yet.</p>
      <p class="small">Images you generate in the Generate tab will appear here.</p>
    </div>

    <div v-else class="gallery-grid">
      <div v-for="(im, i) in images" :key="im.id" class="gallery-card" @click="openIndex = i">
        <img :src="im.thumb_url" :alt="im.params?.prompt || ''" loading="lazy" />
        <div class="g-cap">
          <div class="text-truncate">{{ im.params?.prompt || im.parsed?.Prompt || '' }}</div>
          <div class="opacity-75">{{ im.width }}×{{ im.height }} · seed {{ im.resolved_seed || im.params?.seed }}</div>
        </div>
      </div>
    </div>

    <Lightbox
      v-if="openIndex !== null && images[openIndex]"
      :images="images" :index="openIndex"
      @update:index="openIndex = $event"
      @close="openIndex = null"
      @reuse="(p) => { emit('reuse', p); openIndex = null }"
      @deleted="onDeleted"
    />
  </div>
</template>
