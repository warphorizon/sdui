export function fmtDate(iso) {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return d.toLocaleString(undefined, {
    month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit',
  })
}

export function fmtDuration(ms) {
  if (ms == null || Number.isNaN(Number(ms))) return '—'
  const s = Math.round(Number(ms) / 1000)
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  return `${m}m ${s % 60}s`
}

export function trunc(str, n = 140) {
  const s = String(str || '')
  return s.length > n ? s.slice(0, n - 1) + '…' : s
}

export function fmtSeed(seed, resolved) {
  if (resolved) return String(resolved)
  if (seed === -1 || seed == null) return 'random'
  return String(seed)
}

export function fmtWeight(v) {
  return Number(v || 0).toFixed(1)
}
