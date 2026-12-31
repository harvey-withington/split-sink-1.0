import { app, type Service } from './bridge'
import { attempt } from './ui.svelte'

// What people reported about the services. It is asked for once, when something
// first shows it.

let list = $state<Service[]>([])
let asked = false

export const services = {
  get all(): Service[] {
    return list
  },
}

export async function loadServices(): Promise<void> {
  if (asked) return
  asked = true
  await attempt(async () => {
    list = await app().Services()
    list = await app().RefreshServices()
  })
}

export const findService = (id: string, variant: string): Service | undefined =>
  list.find((one) => one.id === id && one.variant === variant)

export const serviceName = ({ name, variant }: Service): string => (variant ? `${name}: ${variant}` : name)
