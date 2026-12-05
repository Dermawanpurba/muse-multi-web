export function formatDateId(epochMs: number): string {
  if (!epochMs || epochMs <= 0) return 'Belum pernah'
  return new Intl.DateTimeFormat('id-ID', {
    day: 'numeric',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(epochMs))
}

export function formatNumberId(value: number): string {
  return new Intl.NumberFormat('id-ID').format(value)
}

export function formatBytesId(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB']
  let idx = 0
  let v = bytes
  while (v >= 1024 && idx < units.length - 1) {
    v /= 1024
    idx++
  }
  return `${v.toFixed(idx === 0 ? 0 : 2)} ${units[idx]}`
}
