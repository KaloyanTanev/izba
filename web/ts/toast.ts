// The toast shared by the map and the Cellar: the server answers a bottle
// action with a toast fragment (with an Undo button for drink and remove),
// and it stays for as long as the undo token lives.

export const TOAST_MS = 15000

const FAILED =
  '<div class="toast toast--error" role="alert">Something went wrong. Please try again.</div>'

let timer: number | undefined

/** Shows a toast fragment from the server; replaces the one showing. */
export function showToast(html: string): void {
  let host = document.getElementById('toast')
  if (!host) {
    host = document.createElement('div')
    host.id = 'toast'
    document.body.append(host)
  }
  const shown = host
  const doc = new DOMParser().parseFromString(html, 'text/html')
  shown.replaceChildren(
    ...[...doc.body.childNodes].map((n) => document.importNode(n, true)),
  )
  window.clearTimeout(timer)
  timer = window.setTimeout(() => shown.replaceChildren(), TOAST_MS)
}

/** POSTs for a toast fragment; a network failure comes back as an error toast. */
export async function postAction(
  url: string,
  body?: URLSearchParams,
): Promise<{ ok: boolean; html: string }> {
  try {
    const res = await fetch(url, {
      method: 'POST',
      headers: { 'X-Fragment': 'true' },
      body,
    })
    return { ok: res.ok, html: await res.text() }
  } catch {
    return { ok: false, html: FAILED }
  }
}

/** The Undo button of the toast on screen, if it has one. */
export function undoButton(): HTMLElement | null {
  return document.querySelector<HTMLElement>('#toast [data-undo]')
}

/** Undo posts, shows the answer, then lets the page redraw. Call once. */
export function initUndo(after: () => Promise<void>): void {
  document.addEventListener('click', async (e) => {
    const undo = (e.target as HTMLElement).closest<HTMLElement>('[data-undo]')
    if (!undo) return
    e.preventDefault()
    const { html } = await postAction(undo.dataset.undo as string)
    showToast(html)
    await after()
  })
}
