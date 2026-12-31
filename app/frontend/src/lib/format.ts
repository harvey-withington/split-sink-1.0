const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'] as const

/** A size as Explorer shows it: 1 KB is 1024 bytes. */
export function formatBytes(bytes: number): string {
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit += 1
  }
  return new Intl.NumberFormat('en', {
    style: 'unit',
    unit: units[unit],
    unitDisplay: unit === 0 ? 'long' : 'short',
    maximumFractionDigits: value < 10 && unit > 0 ? 1 : 0,
  }).format(value)
}

/** A Go time as local text, or "" for Go's zero time. */
export function formatTime(time: string): string {
  if (!time || time.startsWith('0001-')) return ''
  return new Date(time).toLocaleString('en', { dateStyle: 'medium', timeStyle: 'short' })
}

/** A day, given as 2026-12-31. */
export function formatDate(day: string): string {
  return new Date(`${day}T00:00:00`).toLocaleDateString('en', { dateStyle: 'medium' })
}
