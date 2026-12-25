// Thin REST/SSE wrapper around the Go backend (/api/*). See AGENTS.md for the contract.

// sd.cpp sample_method id -> AUTOMATIC1111 display name.
// Mirrors samplerA1111 in metadata.go — keep in sync.
export const SAMPLER_DISPLAY = {
  euler: 'Euler', euler_a: 'Euler a', heun: 'Heun', dpm2: 'DPM2',
  'dpm++2s_a': 'DPM++ 2S a', 'dpm++2m': 'DPM++ 2M', 'dpm++2mv2': 'DPM++ 2M v2',
  'dpm++2m_sde': 'DPM++ 2M SDE', 'dpm++2m_sde_bt': 'DPM++ 2M SDE BT',
  ipndm: 'IPNDM', ipndm_v: 'IPNDM V', lcm: 'LCM', ddim_trailing: 'DDIM',
  tcd: 'TCD', res_multistep: 'ResMultistep', res_2s: 'RES 2S',
  er_sde: 'ER SDE', euler_cfg_pp: 'Euler CFG++', euler_a_cfg_pp: 'Euler a CFG++',
  euler_ge: 'Euler GE', lms: 'LMS',
}
const DISPLAY_TO_ID = Object.fromEntries(Object.entries(SAMPLER_DISPLAY).map(([k, v]) => [v.toLowerCase(), k]))

export function samplerLabel(id) {
  if (!id) return '—'
  return SAMPLER_DISPLAY[String(id).toLowerCase()] || id
}

// Images imported from disk carry A1111 display names in their infotext;
// map those back to sd.cpp ids when reusing settings.
export function samplerIdFromDisplay(name, knownIds) {
  if (!name) return name
  if (knownIds && knownIds.includes(name)) return name
  return DISPLAY_TO_ID[String(name).toLowerCase()] || name
}

export const FALLBACK_SAMPLERS = Object.keys(SAMPLER_DISPLAY)
export const FALLBACK_SCHEDULERS = [
  'karras', 'discrete', 'normal', 'exponential', 'ays', 'gits', 'sgm_uniform',
  'simple', 'smoothstep', 'kl_optimal', 'lcm', 'logit_normal', 'flux', 'beta',
]

async function req(method, path, body) {
  const opts = { method, headers: {} }
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json'
    opts.body = JSON.stringify(body)
  }
  const res = await fetch(path, opts)
  const text = await res.text()
  let data = null
  try { data = text ? JSON.parse(text) : null } catch { data = { error: text } }
  if (!res.ok) {
    throw new Error((data && data.error) || `request failed (${res.status})`)
  }
  return data
}

export const api = {
  health: () => req('GET', '/api/health'),
  catalog: (refresh = false) => req('GET', `/api/catalog${refresh ? '?refresh=1' : ''}`),
  jobs: (params = '') => req('GET', `/api/jobs${params}`),
  job: (id) => req('GET', `/api/jobs/${id}`),
  createJob: (params) => req('POST', '/api/jobs', params),
  cancelJob: (id) => req('POST', `/api/jobs/${id}/cancel`),
  retryJob: (id) => req('POST', `/api/jobs/${id}/retry`),
  deleteJob: (id) => req('DELETE', `/api/jobs/${id}`),
  images: (params = '?limit=500') => req('GET', `/api/images${params}`),
  image: (id) => req('GET', `/api/images/${id}`),
  deleteImage: (id) => req('DELETE', `/api/images/${id}`),
  presets: () => req('GET', '/api/presets'),
  createPreset: (p) => req('POST', '/api/presets', p),
  updatePreset: (id, p) => req('PUT', `/api/presets/${id}`, p),
  deletePreset: (id) => req('DELETE', `/api/presets/${id}`),
  getSettings: () => req('GET', '/api/settings'),
  putSettings: (s) => req('PUT', '/api/settings', s),
}

// connectEvents opens the SSE stream. onJob(jobLight), onDeleted(id), onTick() fire as updates arrive.
export function connectEvents(handlers) {
  const es = new EventSource('/api/events')
  es.addEventListener('update', (e) => {
    try {
      const msg = JSON.parse(e.data)
      if (msg.type === 'job') handlers.onJob?.(msg.job)
      else if (msg.type === 'job_deleted') handlers.onDeleted?.(msg.id)
    } catch { /* ignore malformed frames */ }
    handlers.onTick?.()
  })
  es.addEventListener('error', () => handlers.onDisconnect?.())
  return es
}
