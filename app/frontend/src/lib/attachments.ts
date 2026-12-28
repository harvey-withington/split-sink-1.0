import type { Attachment } from 'svelte/attachments'

/** Says whether an element is on screen, now and whenever that changes. */
export function onScreen(onchange: (visible: boolean) => void): Attachment {
  return (node) => {
    if (typeof IntersectionObserver === 'undefined') return onchange(true)
    const observer = new IntersectionObserver((entries) => onchange(entries.at(-1)?.isIntersecting ?? false))
    observer.observe(node)
    return () => observer.disconnect()
  }
}
