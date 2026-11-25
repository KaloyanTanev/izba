// Everything the sheets share (see css/base.css). Under 768px a .sheet is a
// bottom sheet that slides in; from 768px up the CSS shows it inline and these
// only keep the state class in step. This module is the one owner of:
//   - the phone/desktop switch (one media query, one change listener),
//   - making the page behind an open phone sheet inert,
//   - aria-hidden and the dialog role of every sheet,
//   - the grab bar and the round close button every sheet shares.
// aria-hidden is set only on the phone: on desktop a sheet is always visible,
// so hiding it would hide content from assistive tech.

import { button, el, t } from './dom'

const query = window.matchMedia('(max-width: 767px)')

export const isPhone = () => query.matches

/** Every sheet that was registered, with the ids of what it covers. */
const sheets = new Map<HTMLElement, string[]>()
const viewportListeners: (() => void)[] = []

/** Makes the elements with these ids inert (phone only), or live again. */
export function setInertBehind(ids: string[], on: boolean): void {
  for (const id of ids) {
    document.getElementById(id)?.toggleAttribute('inert', on && isPhone())
  }
}

function hasName(sheet: HTMLElement): boolean {
  return (
    sheet.hasAttribute('aria-label') || sheet.hasAttribute('aria-labelledby')
  )
}

// Re-reads every sheet's state into aria-hidden, the role and the inert page.
function sync(): void {
  const phone = isPhone()
  const covered = new Set<string>()
  for (const [sheet, behind] of sheets) {
    const open = sheet.classList.contains('is-open')
    if (phone && !open) sheet.setAttribute('aria-hidden', 'true')
    else sheet.removeAttribute('aria-hidden')
    // A phone sheet blocks the page; inline on desktop it is just a region.
    if (phone && hasName(sheet)) {
      sheet.setAttribute('role', 'dialog')
      sheet.setAttribute('aria-modal', 'true')
    } else {
      sheet.setAttribute('role', 'region')
      sheet.removeAttribute('aria-modal')
    }
    if (open) for (const id of behind) covered.add(id)
  }
  const all = new Set([...sheets.values()].flat())
  for (const id of all) setInertBehind([id], covered.has(id))
}

// The single listener: crossing 768px (a rotation, a resized window) re-syncs
// every sheet, then tells the pages so they can move what depends on it.
query.addEventListener('change', () => {
  sync()
  for (const listener of viewportListeners) listener()
})

/** Calls back when the viewport crosses 768px, after the sheets re-synced. */
export function onViewportChange(listener: () => void): void {
  viewportListeners.push(listener)
}

/** Declares a sheet and the ids of the page parts it covers while open. */
export function registerSheet(el: HTMLElement, behind: string[] = []): void {
  sheets.set(el, behind)
  sync()
}

/** Opens the sheet and moves focus into it. */
export function openSheet(el: HTMLElement): void {
  el.classList.add('is-open')
  if (!el.hasAttribute('tabindex')) el.setAttribute('tabindex', '-1')
  sync()
  el.focus({ preventScroll: true })
}

/** Closes the sheet. */
export function closeSheet(el: HTMLElement): void {
  el.classList.remove('is-open')
  sync()
}

// ---- dragging ------------------------------------------------------------

const DRAG_PX = 6

type DragHandlers = {
  start: () => void
  /** `dy` is how far down the pointer is from where it started. */
  move: (dy: number) => void
  end: (dy: number, dragged: boolean, cancelled: boolean) => void
}

/**
 * Pointer handling for a grab bar: capture, a small dead zone so a tap is not
 * a drag, and one `end` call. Only the handle has touch-action:none, so a
 * drag on it never scrolls or pans what is underneath.
 */
export function trackDrag(handle: HTMLElement, h: DragHandlers): void {
  let startY = 0
  let dragging = false
  handle.addEventListener('pointerdown', (e) => {
    handle.setPointerCapture(e.pointerId)
    startY = e.clientY
    dragging = false
    h.start()
  })
  handle.addEventListener('pointermove', (e) => {
    if (!handle.hasPointerCapture(e.pointerId)) return
    const dy = e.clientY - startY
    if (!dragging && Math.abs(dy) < DRAG_PX) return
    dragging = true
    h.move(dy)
  })
  const end = (e: PointerEvent, cancelled: boolean) => {
    if (!handle.hasPointerCapture(e.pointerId)) return
    handle.releasePointerCapture(e.pointerId)
    h.end(e.clientY - startY, dragging, cancelled)
    dragging = false
  }
  handle.addEventListener('pointerup', (e) => end(e, false))
  handle.addEventListener('pointercancel', (e) => end(e, true))
}

/**
 * The grab bar of a sheet that cannot be resized: a tap or a drag down past a
 * threshold closes it, a short drag springs back.
 */
export function sheetHandle(close: () => void): HTMLElement {
  const handle = button('sheet__handle', '')
  // Decorative: the round close button is the accessible way out.
  handle.setAttribute('aria-hidden', 'true')
  handle.tabIndex = -1
  const sheet = () => handle.closest<HTMLElement>('.sheet')
  trackDrag(handle, {
    start: () => {},
    move: (dy) => {
      const s = sheet()
      s?.classList.add('is-dragging')
      if (s) s.style.transform = `translateY(${Math.max(0, dy)}px)`
    },
    end: (dy, dragged, cancelled) => {
      const s = sheet()
      const far = Math.min(120, (s?.offsetHeight ?? 400) * 0.3)
      s?.classList.remove('is-dragging')
      if (s) s.style.transform = ''
      if (!cancelled && (!dragged || dy > far)) close()
    },
  })
  return handle
}

/** The round "×" every sheet closes with (44px, see css/base.css). */
export function closeButton(close: () => void): HTMLButtonElement {
  const b = button('sheet__close', '×')
  b.setAttribute('aria-label', t('close'))
  b.addEventListener('click', close)
  return b
}

/** A sheet's title with its close button. */
export function sheetHead(title: string, close: () => void): HTMLElement {
  const head = el('div', 'sheet__head')
  head.append(el('h3', 'sheet__title', title), closeButton(close))
  return head
}
