<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { offset, flip, shift, useFloating } from '@floating-ui/vue'

const props = defineProps({
  loras: { type: Array, default: () => [] }, // selected: [{path,name,multiplier}] (mutated in place)
  catalogLoras: { type: Array, default: () => [] }, // [{path,name,display_path}]
})

const query = ref('')
const inputEl = ref(null)
const boxRef = ref(null)
const dropRef = ref(null)
const dropOpen = ref(false)
const { floatingStyles: dropStyles } = useFloating(boxRef, dropRef, {
  placement: 'bottom-start',
  middleware: [offset(4), flip(), shift({ padding: 8 })],
})

const popOpen = ref(false)
const popIndex = ref(-1)
const anchorEl = ref(null)
const popRef = ref(null)
const { floatingStyles: popStyles } = useFloating(anchorEl, popRef, {
  placement: 'top',
  middleware: [offset(8), flip(), shift({ padding: 8 })],
})

const filtered = computed(() => {
  // Empty query (e.g. just clicked/focused the box) shows every not-yet-added LoRA;
  // the dropdown caps its height and scrolls. Typing narrows the list.
  const q = query.value.trim().toLowerCase()
  const taken = new Set(props.loras.map((l) => l.path))
  return props.catalogLoras
    .filter((l) => !taken.has(l.path))
    .filter((l) => !q || (l.display_path || l.name || l.path).toLowerCase().includes(q))
})

function addLora(entry) {
  props.loras.push({ path: entry.path, name: entry.name || entry.display_path || entry.path, multiplier: 1.0 })
  query.value = ''
  inputEl.value?.focus()
}

function onKeydown(e) {
  if (e.key === 'Enter') {
    e.preventDefault()
    if (filtered.value[0]) addLora(filtered.value[0])
  } else if (e.key === 'Backspace' && !query.value && props.loras.length) {
    props.loras.pop()
  } else if (e.key === 'Escape') {
    dropOpen.value = false; popOpen.value = false
  }
}

function openBadge(i, el) {
  popIndex.value = i
  anchorEl.value = el
  popOpen.value = true
}

function clampRound(v) {
  const n = Math.round(Number(v) * 10) / 10
  if (Number.isNaN(n)) return 0
  return Math.min(3, Math.max(-2, n))
}

function setWeight(i, v) {
  if (props.loras[i]) props.loras[i].multiplier = clampRound(v)
}

function onWheel(e) {
  if (popIndex.value < 0) return
  e.preventDefault()
  const cur = props.loras[popIndex.value]?.multiplier || 0
  setWeight(popIndex.value, cur + (e.deltaY < 0 ? 0.1 : -0.1))
}

function removeBadge(i) {
  props.loras.splice(i, 1)
  popOpen.value = false
}

function onDocMouseDown(e) {
  if (dropOpen.value && dropRef.value && !dropRef.value.contains(e.target) && boxRef.value && !boxRef.value.contains(e.target)) {
    dropOpen.value = false
  }
  if (popOpen.value && popRef.value && !popRef.value.contains(e.target) && anchorEl.value && !anchorEl.value.contains(e.target)) {
    popOpen.value = false
  }
}
onMounted(() => document.addEventListener('mousedown', onDocMouseDown))
onBeforeUnmount(() => document.removeEventListener('mousedown', onDocMouseDown))
</script>

<template>
  <div class="position-relative">
    <div ref="boxRef" class="lora-box" @click="inputEl?.focus()">
      <button
        v-for="(l, i) in loras" :key="l.path + '-' + i"
        type="button"
        class="badge text-bg-primary lora-badge"
        :title="`${l.name || l.path} — click to adjust weight`"
        @click.stop="openBadge(i, $event.currentTarget)"
      >
        <i class="bi bi-puzzle"></i>{{ l.name || l.path }}
        <span class="fw-normal opacity-75">×{{ Number(l.multiplier).toFixed(1) }}</span>
      </button>
      <input
        ref="inputEl" v-model="query" type="text" autocomplete="off" spellcheck="false"
        :placeholder="loras.length ? 'add another…' : catalogLoras.length ? 'click to browse, or type to search…' : 'no LoRAs found on server'"
        @focus="dropOpen = true"
        @keydown="onKeydown"
      />
    </div>
    <div v-if="!catalogLoras.length" class="form-text">No LoRA files were reported by the server.</div>

    <Teleport to="body">
      <div v-if="dropOpen && catalogLoras.length" ref="dropRef" class="fpop p-1" :style="dropStyles" style="width:min(380px,92vw);max-height:300px;overflow-y:auto">
        <button
          v-for="l in filtered" :key="l.path" type="button"
          class="dropdown-item d-flex justify-content-between align-items-center"
          @mousedown.prevent="addLora(l)"
        >
          <span class="text-truncate">{{ l.display_path || l.name || l.path }}</span>
          <i class="bi bi-plus-circle ms-2"></i>
        </button>
        <div v-if="!filtered.length" class="small text-secondary px-2 py-1">
          {{ query.trim() ? 'No matches.' : 'All available LoRAs are already added.' }}
        </div>
      </div>

      <div v-if="popOpen && loras[popIndex]" ref="popRef" class="fpop" :style="popStyles" style="width:250px" @wheel="onWheel">
        <div class="small text-truncate mb-1" :title="loras[popIndex].name || loras[popIndex].path">
          <i class="bi bi-puzzle me-1"></i>{{ loras[popIndex].name || loras[popIndex].path }}
        </div>
        <div class="d-flex align-items-center gap-2">
          <input
            type="range" class="form-range flex-grow-1" min="-2" max="3" step="0.1"
            :value="loras[popIndex].multiplier"
            @input="setWeight(popIndex, $event.target.value)"
          />
          <input
            type="number" class="form-control form-control-sm text-center" style="width:74px"
            min="-2" max="3" step="0.1"
            :value="Number(loras[popIndex].multiplier).toFixed(1)"
            @change="setWeight(popIndex, $event.target.value)"
            @keydown.enter.prevent="setWeight(popIndex, $event.target.value)"
          />
        </div>
        <div class="d-flex justify-content-between align-items-center mt-1">
          <span class="small text-secondary">scroll or type · 0.1 steps</span>
          <button class="btn btn-sm btn-outline-danger" @click="removeBadge(popIndex)">
            <i class="bi bi-trash me-1"></i>Remove
          </button>
        </div>
      </div>
    </Teleport>
  </div>
</template>
