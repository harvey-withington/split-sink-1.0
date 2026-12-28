export const themes = ['system', 'dark', 'light'] as const
export type Theme = (typeof themes)[number]

const storageKey = 'split-sink-theme'

function kept(): Theme {
  const value = localStorage.getItem(storageKey)
  return themes.find((theme) => theme === value) ?? 'system'
}

export const appearance = $state<{ theme: Theme }>({ theme: kept() })

const windowsIsLight = () => window.matchMedia?.('(prefers-color-scheme: light)')

function apply(): void {
  const { theme } = appearance
  const light = theme === 'light' || (theme === 'system' && windowsIsLight()?.matches)
  document.documentElement.dataset.theme = light ? 'light' : 'dark'
  // The title bar is drawn by Windows.
  if (theme === 'system') window.runtime?.WindowSetSystemDefaultTheme?.()
  else if (light) window.runtime?.WindowSetLightTheme?.()
  else window.runtime?.WindowSetDarkTheme?.()
}

export function setTheme(theme: Theme): void {
  appearance.theme = theme
  localStorage.setItem(storageKey, theme)
  apply()
}

/** Applies the chosen theme, and follows Windows when it changes. */
export function followTheme(): void {
  apply()
  windowsIsLight()?.addEventListener('change', apply)
}
