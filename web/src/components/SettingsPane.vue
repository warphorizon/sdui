<script setup>
import { ref } from 'vue'
import { samplerLabel } from '../api.js'
import LoraSelector from './LoraSelector.vue'
import AspectPicker from './AspectPicker.vue'

const props = defineProps({
  form: Object,
  variant: Object,
  samplers: Array,
  schedulers: Array,
  sizeMultiple: { type: Number, default: 8 },
  catalogLoras: { type: Array, default: () => [] },
})

const negOpen = ref(false) // negative prompt accordion starts collapsed

function onSeedInput(ev) {
  const v = Number(ev.target.value)
  if (Number.isFinite(v)) props.form.seed = Math.trunc(v)
}

function toggleSeedRandom() {
  props.form.seed_random = !props.form.seed_random
  if (props.form.seed_random) props.form.seed = -1
  else if (!props.form.seed || props.form.seed < 0) props.form.seed = Math.floor(Math.random() * 2 ** 31)
}
</script>

<template>
  <div>
    <div class="mb-3">
      <label class="form-label" for="prompt"><i class="bi bi-chat-left-text me-1"></i>Positive prompt</label>
      <textarea id="prompt" v-model="form.prompt" class="form-control" rows="4" placeholder="a photograph of a cat sitting on a chair, golden hour…"></textarea>
    </div>

    <div class="accordion mb-3" id="negAccordion">
      <div class="accordion-item">
        <h2 class="accordion-header">
          <button class="accordion-button py-2" :class="{ collapsed: !negOpen }" type="button" @click="negOpen = !negOpen">
            <i class="bi bi-chat-left-dots me-2"></i>Negative prompt
            <span v-if="form.negative_prompt" class="badge text-bg-secondary ms-2">set</span>
          </button>
        </h2>
        <div class="accordion-collapse collapse" :class="{ show: negOpen }">
          <div class="accordion-body p-2">
            <textarea v-model="form.negative_prompt" class="form-control" rows="3" placeholder="blurry, deformed, watermark…"></textarea>
          </div>
        </div>
      </div>
    </div>

    <div class="mb-3">
      <label class="form-label"><i class="bi bi-puzzle me-1"></i>LoRAs</label>
      <LoraSelector :loras="form.loras" :catalog-loras="catalogLoras" />
    </div>

    <div class="card mb-3">
      <div class="card-body py-2">
        <div class="form-label mb-2"><i class="bi bi-aspect-ratio me-1"></i>Resolution</div>
        <AspectPicker :form="form" :size-multiple="sizeMultiple" />
      </div>
    </div>

    <div class="card mb-3">
      <div class="card-body py-2">
        <div class="form-label mb-2"><i class="bi bi-gear me-1"></i>Sampling</div>

        <div class="row g-2 mb-2">
          <div class="col-6">
            <label class="form-label small text-secondary mb-1">Sampler</label>
            <select v-model="form.sampler" class="form-select">
              <option v-for="s in samplers" :key="s" :value="s">{{ samplerLabel(s) }}</option>
            </select>
          </div>
          <div class="col-6">
            <label class="form-label small text-secondary mb-1">Scheduler</label>
            <select v-model="form.scheduler" class="form-select">
              <option v-for="s in schedulers" :key="s" :value="s">{{ s }}</option>
            </select>
          </div>
        </div>

        <label class="form-label small text-secondary mb-1 d-flex justify-content-between">
          <span>Steps</span><span class="text-body">{{ form.steps }}</span>
        </label>
        <div class="d-flex gap-2 align-items-center mb-2">
          <input v-model.number="form.steps" type="range" class="form-range flex-grow-1" min="1" max="100" step="1" />
          <input v-model.number="form.steps" type="number" class="form-control" style="width:76px" min="1" max="200" />
        </div>

        <label class="form-label small text-secondary mb-1 d-flex justify-content-between">
          <span>CFG scale</span><span class="text-body">{{ Number(form.cfg).toFixed(1) }}</span>
        </label>
        <div class="d-flex gap-2 align-items-center mb-2">
          <input v-model.number="form.cfg" type="range" class="form-range flex-grow-1" min="0" max="20" step="0.1" />
          <input v-model.number="form.cfg" type="number" class="form-control" style="width:76px" min="0" max="30" step="0.1" />
        </div>

        <div class="row g-2">
          <div class="col-8">
            <label class="form-label small text-secondary mb-1">Seed</label>
            <div class="input-group">
              <input
                :value="form.seed_random ? '' : form.seed" type="number" class="form-control"
                :placeholder="form.seed_random ? 'random on queue' : 'seed'"
                :disabled="form.seed_random"
                @input="onSeedInput"
                @change="onSeedInput"
              />
              <button class="btn btn-outline-secondary" type="button" :title="form.seed_random ? 'fixed seed' : 'random seed'" @click="toggleSeedRandom">
                <i class="bi" :class="form.seed_random ? 'bi-dice-5' : 'bi-123'"></i>
              </button>
            </div>
          </div>
          <div v-if="variant?.clip_skip" class="col-4">
            <label class="form-label small text-secondary mb-1">Clip skip</label>
            <select v-model.number="form.clip_skip" class="form-select">
              <option :value="-1">off</option>
              <option :value="1">1</option><option :value="2">2</option>
              <option :value="3">3</option><option :value="4">4</option>
            </select>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
