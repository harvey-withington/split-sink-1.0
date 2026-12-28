import { errorText } from './bridge'

export type ToastKind = 'info' | 'error'

export interface Toast {
  id: number
  message: string
  kind: ToastKind
}

const infoMs = 5000

let nextId = 1

export const toasts = $state<{ items: Toast[] }>({ items: [] })

export function dismissToast(id: number): void {
  toasts.items = toasts.items.filter((toast) => toast.id !== id)
}

/** Shows a message in the corner. Errors stay until dismissed. */
export function showToast(message: string, kind: ToastKind = 'info'): void {
  const id = nextId++
  toasts.items = [...toasts.items.filter((toast) => toast.message !== message), { id, message, kind }]
  if (kind === 'info') setTimeout(() => dismissToast(id), infoMs)
}

/** Runs a call to Go and shows its error. Reports whether it worked. */
export async function attempt(action: () => Promise<void>): Promise<boolean> {
  try {
    await action()
    return true
  } catch (err) {
    showToast(errorText(err), 'error')
    return false
  }
}

export interface Confirmation {
  title: string
  message: string
  confirmLabel: string
  danger?: boolean
}

interface Pending extends Confirmation {
  answer: (yes: boolean) => void
}

export const confirmation = $state<{ current: Pending | null }>({ current: null })

/** Asks in a ConfirmDialog. A second question answers the first with no. */
export function confirmAction(question: Confirmation): Promise<boolean> {
  confirmation.current?.answer(false)
  return new Promise((resolve) => {
    confirmation.current = {
      ...question,
      answer: (yes) => {
        confirmation.current = null
        resolve(yes)
      },
    }
  })
}
