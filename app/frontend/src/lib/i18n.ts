import en from '../locales/en.json'

export type MessageKey = keyof typeof en

/** The text for key, with each {name} replaced from values. */
export function t(key: MessageKey, values: Record<string, string | number> = {}): string {
  return en[key].replace(/\{(\w+)\}/g, (whole, name: string) => String(values[name] ?? whole))
}
