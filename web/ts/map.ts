// Home page: a clustered map of the wines, a list of the wines in view, and
// the wine panel (an HTML fragment). Every dynamic string is set with
// textContent or setAttribute; the panel and toast come from templ.
import {
  LngLatBounds,
  type Map as MapLibre,
  Marker,
  MercatorCoordinate,
  Popup,
} from 'maplibre-gl'
import { createMap } from './basemap'
import {
  filterFromParams,
  filterToParams,
  type MapFilter,
  type MapWine,
  matches,
} from './map_filter'
import {
  closeSheet,
  openSheet,
  registerSheet,
  sheetHandle,
  trackDrag,
} from './sheet'
import { initSlotPicker } from './slot_picker'
import { initUndo, postAction, showToast, undoButton } from './toast'

const EUROPE: [number, number] = [10, 50]

const byId = <T extends HTMLElement>(id: string) =>
  document.getElementById(id) as T | null

let wines: MapWine[] = []
let filter: MapFilter = filterFromParams(new URLSearchParams(location.search))
let selectedId: number | null = null
// What opened the panel, so closing it can give focus back.
let opener: { kind: 'row' | 'pin'; id: number } | null = null
// Null without WebGL: the list and panel work without the map.
let map: MapLibre | null = null
// Each wine's own pin, made once; and the marker that shows each wine on the
// map now, its pin or the cluster it is in.
const pins = new Map<number, Marker>()
const shownBy = new Map<number, Marker>()
let onMap = new Set<Marker>()

// ---- URL ---------------------------------------------------------------

function syncURL(extra?: (p: URLSearchParams) => void) {
  const base = new URLSearchParams(location.search)
  extra?.(base)
  history.replaceState(
    null,
    '',
    `${location.pathname}${filterToParams(filter, base)}`,
  )
}

// ---- pins --------------------------------------------------------------

// One burgundy pin for every wine; finished wines are grey (see map.css).
const PIN_SVG =
  '<svg viewBox="0 0 26 34" aria-hidden="true"><path d="M13 1C6.4 1 1.5 6 1.5 12.4c0 8 11.5 20.1 11.5 20.1s11.5-12.1 11.5-20.1C24.5 6 19.6 1 13 1z"/><circle cx="13" cy="12.5" r="4.5"/></svg>'

// Pins closer than this on screen merge into a numbered cluster.
const CLUSTER_PX = 45

// Pins and clusters are focusable and open on Enter or Space, like buttons.
// Their clicks stay away from the map, which would close the popup they open.
function asButton(el: HTMLElement, label: string, run: () => void) {
  el.setAttribute('role', 'button')
  el.setAttribute('tabindex', '0')
  el.setAttribute('title', label)
  el.setAttribute('aria-label', label)
  el.addEventListener('click', (e) => {
    e.stopPropagation()
    run()
  })
  el.addEventListener('keydown', (e) => {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      run()
    }
  })
}

function openFromPin(id: number) {
  opener = { kind: 'pin', id }
  void loadPanel(id)
}

function pinFor(w: MapWine): Marker {
  let m = pins.get(w.id)
  if (!m) {
    const el = document.createElement('div')
    el.className = 'pin'
    el.innerHTML = PIN_SVG
    asButton(el, w.name, () => openFromPin(w.id))
    m = new Marker({ element: el, anchor: 'bottom' })
    pins.set(w.id, m)
  }
  m.getElement().classList.toggle('pin--finished', w.finished)
  return m.setLngLat(w.pin as [number, number])
}

// A click zooms to the cluster's wines; when that can't part them (one spot,
// or the closest zoom) it lists them in a popup instead.
function clusterFor(group: MapWine[]): Marker {
  const bounds = new LngLatBounds()
  for (const w of group) {
    bounds.extend(w.pin as [number, number])
  }
  const el = document.createElement('div')
  el.className = 'pin-cluster'
  el.textContent = String(group.length)
  const m = new Marker({ element: el }).setLngLat(bounds.getCenter())
  asButton(el, `${group.length} wines`, () => {
    if (!map) {
      return
    }
    const oneSpot =
      bounds.getWest() === bounds.getEast() &&
      bounds.getSouth() === bounds.getNorth()
    if (!oneSpot && map.getZoom() < map.getMaxZoom()) {
      map.fitBounds(bounds, {
        padding: 60,
        maxZoom: map.getMaxZoom(),
        linear: true,
      })
      return
    }
    const list = document.createElement('ul')
    list.className = 'pin-list'
    const popup = new Popup({ closeButton: false, offset: 22 })
    for (const w of group) {
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.textContent = w.name
      btn.addEventListener('click', () => {
        popup.remove()
        openFromPin(w.id)
      })
      const li = document.createElement('li')
      li.append(btn)
      list.append(li)
    }
    popup.setLngLat(m.getLngLat()).setDOMContent(list).addTo(map)
  })
  return m
}

// Greedy clustering in world pixels at the current zoom: a pin joins the
// first cluster whose first pin is near enough, or starts its own. It runs
// after every zoom, so a pan keeps the clusters as they are.
function groupPins(list: MapWine[], zoom: number): MapWine[][] {
  const size = 512 * 2 ** zoom
  const groups: { x: number; y: number; wines: MapWine[] }[] = []
  for (const w of list) {
    const c = MercatorCoordinate.fromLngLat(w.pin as [number, number])
    const x = c.x * size
    const y = c.y * size
    const near = groups.find((g) => Math.hypot(g.x - x, g.y - y) < CLUSTER_PX)
    if (near) {
      near.wines.push(w)
    } else {
      groups.push({ x, y, wines: [w] })
    }
  }
  return groups.map((g) => g.wines)
}

function rebuildMarkers() {
  if (!map) {
    return
  }
  const keep = new Set(wines.map((w) => w.id))
  for (const [id, m] of pins) {
    if (!keep.has(id)) {
      m.remove()
      pins.delete(id)
    }
  }
  shownBy.clear()
  const next = new Set<Marker>()
  const visible = wines.filter((w) => w.pin && matches(w, filter))
  for (const group of groupPins(visible, map.getZoom())) {
    const m = group.length === 1 ? pinFor(group[0]) : clusterFor(group)
    next.add(m)
    for (const w of group) {
      shownBy.set(w.id, m)
    }
  }
  // Pins that stay are left in place, so one with focus keeps it.
  for (const m of onMap) {
    if (!next.has(m)) {
      m.remove()
    }
  }
  for (const m of next) {
    if (!onMap.has(m)) {
      m.addTo(map)
    }
  }
  onMap = next
}

function setHover(id: number, on: boolean) {
  // A clustered pin is highlighted through the cluster that holds it.
  shownBy.get(id)?.getElement().classList.toggle('pin--hover', on)
}

// ---- list --------------------------------------------------------------

function rowFor(w: MapWine): HTMLLIElement {
  const li = document.createElement('li')
  const btn = document.createElement('button')
  btn.type = 'button'
  btn.className = 'home__row'
  btn.dataset.id = String(w.id)
  if (w.id === selectedId) {
    btn.classList.add('home__row--selected')
  }
  if (w.thumb) {
    const img = document.createElement('img')
    img.setAttribute('src', w.thumb)
    img.setAttribute('alt', '')
    img.setAttribute('loading', 'lazy')
    btn.append(img)
  }
  const text = document.createElement('span')
  text.className = 'home__row-text'
  const name = document.createElement('strong')
  name.textContent = w.name
  const meta = document.createElement('span')
  const where = w.regionName || w.countryName
  const bottles = w.finished
    ? 'finished'
    : `${w.bottles} ${w.bottles === 1 ? 'bottle' : 'bottles'}`
  meta.textContent = [
    w.year === null ? '' : String(w.year),
    where,
    w.typeLabel,
    bottles,
    w.pin ? '' : 'no map pin',
  ]
    .filter(Boolean)
    .join(' · ')
  text.append(name, meta)
  if (w.slots.length > 0) {
    const slots = document.createElement('small')
    slots.textContent = w.slots.join(', ')
    text.append(slots)
  }
  btn.append(text)
  li.append(btn)
  return li
}

function renderList() {
  const list = byId('wine-list')
  if (!list) {
    return
  }
  const bounds = map?.getBounds()
  const shown = wines.filter((w) => matches(w, filter))
  const inView = shown.filter(
    (w) => w.pin && (!bounds || bounds.contains(w.pin)),
  )
  const noPin = shown.filter((w) => !w.pin)
  list.replaceChildren(...[...inView, ...noPin].map(rowFor))
  const count = byId('list-count')
  if (count) {
    const n = inView.length + noPin.length
    count.textContent = `${n} ${n === 1 ? 'wine' : 'wines'}`
  }
}

function applyFilter() {
  rebuildMarkers()
  renderList()
  syncURL()
}

// ---- data --------------------------------------------------------------

async function refreshWines(): Promise<void> {
  try {
    const res = await fetch('/wines.json', {
      headers: { Accept: 'application/json' },
    })
    if (!res.ok) {
      return
    }
    wines = ((await res.json()) as { wines: MapWine[] }).wines
  } catch {
    return
  }
  rebuildMarkers()
  renderList()
}

function fitToPins() {
  if (!map) {
    return
  }
  const bounds = new LngLatBounds()
  for (const w of wines) {
    if (w.pin && matches(w, filter)) {
      bounds.extend(w.pin)
    }
  }
  const cam = bounds.isEmpty()
    ? undefined
    : map.cameraForBounds(bounds, { maxZoom: 7, padding: 30 })
  if (!cam) {
    map.jumpTo({ center: EUROPE, zoom: 3 })
    return
  }
  // Rounded down to a whole zoom level, which leaves room around the pins.
  map.jumpTo({ ...cam, zoom: Math.floor(cam.zoom ?? 3) })
}

// ---- panel -------------------------------------------------------------

async function loadPanel(
  id: number,
  opts: { add?: boolean; error?: string } = {},
): Promise<void> {
  const panel = byId('panel')
  if (!panel) {
    return
  }
  const q = new URLSearchParams()
  if (opts.add) {
    q.set('add', '1')
  }
  if (opts.error) {
    q.set('slot_error', opts.error)
  }
  const qs = q.toString()
  // A reload of the open wine keeps its scroll; a new wine starts at the top.
  const keepScroll =
    panel.classList.contains('is-open') && selectedId === id
      ? panel.scrollTop
      : 0
  try {
    const res = await fetch(`/wines/${id}/panel${qs ? `?${qs}` : ''}`)
    // An error answer leaves the panel as it was.
    if (res.ok) {
      panel.innerHTML = await res.text()
    }
  } catch {
    // handled below: no article means no panel
  }
  if (!panel.querySelector('[data-wine-id]')) {
    closePanel()
    return
  }
  selectedId = id
  document.body.classList.add('panel-open')
  if (!panel.classList.contains('is-open')) {
    openSheet(panel)
  }
  panel.scrollTop = keepScroll
  addPanelHandle(panel)
  initSlotPicker(panel)
  if (opts.error) {
    panel.querySelector('#add-error')?.scrollIntoView({ block: 'center' })
  }
  syncURL((p) => {
    p.set('wine', String(id))
    p.delete('add')
    p.delete('slot_error')
  })
  renderList()
}

// The grab bar of the phone panel sits in the sticky bar beside the close
// button; the panel is swapped on every load, so it is added after each swap.
function addPanelHandle(panel: HTMLElement) {
  const bar = panel.querySelector('.panel__bar')
  if (!bar || bar.querySelector('.sheet__handle')) {
    return
  }
  bar.prepend(
    sheetHandle(() => {
      closePanel()
      restoreFocus()
    }),
  )
}

function restoreFocus() {
  if (!opener) {
    return
  }
  const { kind, id } = opener
  opener = null
  const pin = kind === 'pin' ? shownBy.get(id)?.getElement() : null
  const row = byId('wine-list')?.querySelector<HTMLElement>(`[data-id="${id}"]`)
  ;(pin ?? row)?.focus({ preventScroll: true })
}

function closePanel() {
  const panel = byId('panel')
  if (panel) {
    closeSheet(panel)
    panel.replaceChildren()
  }
  document.body.classList.remove('panel-open')
  selectedId = null
  syncURL((p) => {
    p.delete('wine')
    p.delete('add')
    p.delete('slot_error')
  })
  renderList()
}

async function afterChange() {
  await Promise.all([
    selectedId === null ? Promise.resolve() : loadPanel(selectedId),
    refreshWines(),
  ])
}

// After a bottle action, focus lands on Undo, or on the panel if there is none.
function focusAfterAction() {
  const undo = undoButton()
  const target = undo ?? byId('panel')?.querySelector<HTMLElement>('h2')
  if (target && !undo) {
    target.setAttribute('tabindex', '-1')
  }
  target?.focus({ preventScroll: true })
}

// ---- toast and bottle actions ------------------------------------------

const textOf = (html: string) =>
  (
    new DOMParser().parseFromString(html, 'text/html').body.textContent ?? ''
  ).trim()

async function submitBottleAction(form: HTMLFormElement) {
  const { html } = await postAction(form.action)
  showToast(html)
  await afterChange()
  focusAfterAction()
}

async function submitAddBottles(form: HTMLFormElement) {
  const data = new FormData(form)
  const id = Number(data.get('wine_id'))
  const err = form.querySelector<HTMLElement>('#add-error')
  if (JSON.parse(String(data.get('slots') || '[]')).length === 0) {
    if (err) {
      err.textContent = 'Pick at least one slot.'
    }
    return
  }
  const body = new URLSearchParams()
  for (const [k, v] of data) {
    body.append(k, String(v))
  }
  const { ok, html } = await postAction('/bottles', body)
  if (ok) {
    showToast(html)
    await afterChange()
    return
  }
  // The rack may have changed under us: reload the panel with the slots as
  // they are now and the reason in the error line.
  await loadPanel(id, { add: true, error: textOf(html) })
  await refreshWines()
}

// ---- init --------------------------------------------------------------

function setChip(chip: HTMLElement, on: boolean) {
  chip.setAttribute('aria-pressed', String(on))
  chip.classList.toggle('is-on', on)
}

function initFilterControls() {
  const search = byId<HTMLInputElement>('wine-search')
  const finished = byId<HTMLInputElement>('show-finished')
  const chips = document.querySelectorAll<HTMLButtonElement>(
    '#type-chips [data-type]',
  )
  if (search) {
    search.value = filter.q
    search.addEventListener('input', () => {
      filter = { ...filter, q: search.value }
      applyFilter()
    })
  }
  if (finished) {
    finished.checked = filter.finished
    finished.addEventListener('change', () => {
      filter = { ...filter, finished: finished.checked }
      applyFilter()
    })
  }
  for (const chip of chips) {
    const type = chip.dataset.type as string
    setChip(chip, filter.types.has(type))
    chip.addEventListener('click', () => {
      const types = new Set(filter.types)
      if (types.has(type)) {
        types.delete(type)
      } else {
        types.add(type)
      }
      setChip(chip, types.has(type))
      filter = { ...filter, types }
      applyFilter()
    })
  }
}

function initList() {
  const list = byId('wine-list')
  const rowId = (e: Event) => {
    const row = (e.target as HTMLElement).closest<HTMLElement>('[data-id]')
    return row ? Number(row.dataset.id) : null
  }
  list?.addEventListener('click', (e) => {
    const id = rowId(e)
    if (id !== null) {
      opener = { kind: 'row', id }
      void loadPanel(id)
    }
  })
  for (const [type, on] of [
    ['mouseover', true],
    ['mouseout', false],
    ['focusin', true],
    ['focusout', false],
  ] as const) {
    list?.addEventListener(type, (e) => {
      const id = rowId(e)
      if (id !== null) {
        setHover(id, on)
      }
    })
  }
}

// ---- list sheet (phone) ------------------------------------------------

const SNAPS = [15, 50, 90]

// Tap the handle to cycle the resting heights; drag it to resize and the
// sheet settles on the nearest one. The sheet is a sibling of the map, so a
// drag on it never pans the map.
function initListSheet() {
  const sheet = byId('list-pane')
  const handle = byId('list-handle')
  if (!sheet || !handle) {
    return
  }
  const snap = () => Number(sheet.dataset.snap)
  const setSnap = (n: number) => {
    sheet.dataset.snap = String(n)
    sheet.style.height = ''
  }
  const cycle = () => setSnap(SNAPS[(SNAPS.indexOf(snap()) + 1) % SNAPS.length])
  let startH = 0
  trackDrag(handle, {
    start: () => {
      startH = sheet.getBoundingClientRect().height
    },
    move: (dy) => {
      sheet.classList.add('is-dragging')
      const vh = window.innerHeight / 100
      const h = Math.min(SNAPS[2] * vh, Math.max(SNAPS[0] * vh, startH - dy))
      sheet.style.height = `${h}px`
    },
    end: (_dy, dragged, cancelled) => {
      sheet.classList.remove('is-dragging')
      if (!dragged) {
        if (!cancelled) {
          cycle()
        }
        return
      }
      const pct =
        (sheet.getBoundingClientRect().height / window.innerHeight) * 100
      setSnap(
        SNAPS.reduce((a, b) => (Math.abs(b - pct) < Math.abs(a - pct) ? b : a)),
      )
    },
  })
  // Keyboard activation has no pointer events.
  handle.addEventListener('click', (e) => {
    if (e.detail === 0) {
      cycle()
    }
  })
}

function initPanel() {
  const panel = byId('panel')
  if (panel) {
    registerSheet(panel, ['map', 'list-pane'])
  }
  panel?.addEventListener('submit', (e) => {
    const form = e.target as HTMLFormElement
    if (form.hasAttribute('data-bottle-action')) {
      e.preventDefault()
      void submitBottleAction(form)
    } else if (form.hasAttribute('data-add-bottles')) {
      e.preventDefault()
      void submitAddBottles(form)
    }
  })
  panel?.addEventListener('click', (e) => {
    if ((e.target as HTMLElement).closest('[data-panel-close]')) {
      closePanel()
      restoreFocus()
    }
  })
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && selectedId !== null) {
      closePanel()
      restoreFocus()
    }
  })
  initUndo(afterChange)
}

async function init() {
  const mapEl = byId('map')
  if (!mapEl) {
    return
  }
  map = createMap(mapEl, mapEl.dataset.style, {
    center: EUROPE,
    zoom: 3,
    maxZoom: 17,
  })
  map?.on('zoomend', rebuildMarkers)
  map?.on('moveend', renderList)

  initFilterControls()
  initList()
  initListSheet()
  initPanel()

  await refreshWines()
  fitToPins()
  renderList()

  const params = new URLSearchParams(location.search)
  const wine = Number(params.get('wine'))
  if (wine > 0) {
    await loadPanel(wine, {
      add: params.get('add') === '1',
      error: params.get('slot_error') ?? undefined,
    })
  }
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', () => void init())
} else {
  void init()
}
