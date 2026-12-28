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
    maximumFractionDigits: value < 10 && unit > 0 ? 1 : 0,
  }).format(value)
}
