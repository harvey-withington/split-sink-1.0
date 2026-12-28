import en from '../locales/en.json'

export type MessageKey = keyof typeof en
/** A message with a ".one" and an ".other" form. */
export type CountKey = Extract<MessageKey, `${string}.one`> extends `${infer Key}.one` ? Key : never

type Values = Record<string, string | number>

/** The text for key, with each {name} replaced from values. */
export function t(key: MessageKey, values: Values = {}): string {
  return en[key].replace(/\{(\w+)\}/g, (whole, name: string) => String(values[name] ?? whole))
}

/** The text for count things; {count} is the number. */
export function tn(key: CountKey, count: number, values: Values = {}): string {
  return t(`${key}.${count === 1 ? 'one' : 'other'}`, { ...values, count: count.toLocaleString('en') })
}
