// The Cellar page: every rack stacked, one shared filter state, one
// selection. A bottle card (a bottom sheet on a phone), Drank it / Remove /
// Move with Undo, and "Put a bottle here" in an empty slot. Move works across
// racks: tap Move, then any empty slot in any rack. After any change the
// payload is fetched again and every rack redrawn.

import { renderBottleCard } from './bottle_card'
import { Filters } from './cellar_filters'
import { button, el, format, t } from './dom'
import { compareMatches, isGreat, matches } from './rack_filter'
import {
  buildGrid,
  type CellarBottle,
  type CellarRack,
  capacity,
  emptyKey,
  type GridNodes,
  shapeText,
  yearText,
} from './rack_grid'
import {
  closeSheet,
  isPhone,
  onViewportChange,
  openSheet,
  registerSheet,
  sheetHandle,
  sheetHead,
} from './sheet'
import { initUndo, postAction, showToast, undoButton } from './toast'

type Payload = { racks: CellarRack[] }
type Put = { rack: CellarRack; row: number; column: number }

// What a phone sheet covers: the page behind stays reachable by neither tab
// nor screen reader (the top bar stays).
const COVERED = ['cellar-racks', 'cellar-filters', 'cellar-matches', 'move-bar']

const $ = (id: string) => document.getElementById(id) as HTMLElement

class Cellar {
  private racks: CellarRack[]
  private nodes: GridNodes = { bottles: new Map(), empties: new Map() }
  private selectedId: number | null = null
  private movingId: number | null = null
  private put: Put | null = null
  private detailKey = ''
  // The control that opened a sheet, so closing can give focus back to it.
  private opener: string | null = null
  private readonly filters: Filters

  constructor(data: Payload) {
    this.racks = data.racks
    this.filters = new Filters(() => this.filtersChanged())
    document.addEventListener('keydown', (e) => {
      if (e.key !== 'Escape') {
        return
      }
      if (this.movingId !== null) {
        this.cancelMove()
      } else if (this.selectedId !== null || this.put) {
        this.closeDetail()
      }
    })
    registerSheet($('detail'), COVERED)
    initUndo(() => this.refresh())
    // Rotating a phone across 768px moves the card between "under its rack"
    // and "fixed to the screen".
    onViewportChange(() => this.replaceCard())
  }

  // Puts the open card where the current viewport wants it.
  private replaceCard() {
    const rack = this.put?.rack ?? this.find(this.selectedId)?.rack
    if (rack) {
      this.placeCard($('detail'), rack)
    }
  }

  // ---- drawing ------------------------------------------------------------

  render() {
    this.nodes = { bottles: new Map(), empties: new Map() }
    for (const rack of this.racks) {
      const section = document.getElementById(`rack-${rack.id}`)
      const scroll = section?.querySelector<HTMLElement>('.cellar-rack__scroll')
      if (!section || !scroll) {
        continue
      }
      scroll.replaceChildren(
        buildGrid(
          rack,
          {
            onBottle: (b) => this.select(b.id, `b${b.id}`),
            onEmpty: (r, row, column) => this.clickEmpty(r, row, column),
          },
          this.nodes,
        ),
      )
      const caption = section.querySelector('.cellar-rack__caption')
      if (caption) {
        const where = rack.location ? `${rack.location} · ` : ''
        caption.textContent = `${where}${rack.bottles.length} of ${capacity(rack)} · ${shapeText(rack)}`
      }
    }
    this.filters.build($('cellar-filters'), this.racks)
    this.updateMeta()
    this.update()
  }

  private updateMeta() {
    const meta = document.getElementById('cellar-meta')
    if (!meta) {
      return
    }
    const bottles = this.racks.reduce((n, r) => n + r.bottles.length, 0)
    const slots = this.racks.reduce((n, r) => n + capacity(r), 0)
    const count = (n: number, one: string, many: string) =>
      `${n} ${n === 1 ? one : many}`
    meta.textContent = [
      count(bottles, 'BOTTLE', 'BOTTLES'),
      count(this.racks.length, 'RACK', 'RACKS'),
      count(slots, 'SLOT', 'SLOTS'),
    ].join(' · ')
  }

  private allBottles(): { bottle: CellarBottle; rack: CellarRack }[] {
    return this.racks.flatMap((rack) =>
      rack.bottles.map((bottle) => ({ bottle, rack })),
    )
  }

  private find(id: number | null) {
    return this.allBottles().find((x) => x.bottle.id === id)
  }

  // A filter that hides the picked bottle unpicks it, so its card and ring
  // don't suggest it still matches. A bottle being moved stays put.
  private filtersChanged() {
    const picked = this.find(this.selectedId)
    if (
      picked &&
      this.movingId === null &&
      this.filters.active &&
      !matches(picked.bottle, this.filters.state)
    ) {
      this.selectedId = null
    }
    this.update()
  }

  // State to DOM. Cheap: toggles classes and refills the card and match list.
  private update() {
    const active = this.filters.active
    const hits = this.allBottles().filter((x) =>
      matches(x.bottle, this.filters.state),
    )
    const hitIds = new Set(hits.map((x) => x.bottle.id))
    this.filters.sync(hits.length, this.allBottles().length)

    for (const [id, node] of this.nodes.bottles) {
      node.classList.toggle('slot--off', active && !hitIds.has(id))
      node.classList.toggle('slot--selected', id === this.selectedId)
      node.setAttribute('aria-pressed', String(id === this.selectedId))
    }
    for (const [key, node] of this.nodes.empties) {
      const putKey = this.put
        ? emptyKey(this.put.rack.id, this.put.row, this.put.column)
        : null
      node.classList.toggle(
        'slot--target',
        this.movingId !== null || key === putKey,
      )
    }
    this.renderMatches(
      active,
      hits.map((x) => x.bottle),
    )
    this.renderDetail()
    this.renderMoveBar()
  }

  private renderMatches(active: boolean, hits: CellarBottle[]) {
    const host = $('cellar-matches')
    host.hidden = !active
    if (!active) {
      host.replaceChildren()
      return
    }
    const open = (host as HTMLDetailsElement).open
    const summary = el(
      'summary',
      '',
      hits.length > 0
        ? format(t('matchingBottles'), { n: hits.length })
        : t('noMatches'),
    )
    const state = this.filters.state
    const foodOn = state.food.size > 0
    const rows = [...hits].sort(compareMatches(state)).map((bottle) => {
      const rack = this.find(bottle.id)?.rack
      const row = button('cellar__match', '')
      row.dataset.itemId = String(bottle.id)
      const info = el('span', 'cellar__match-info')
      info.append(
        el('strong', '', `${bottle.name} ${yearText(bottle)}`),
        el(
          'span',
          'caption',
          [bottle.countryName ?? bottle.country, bottle.typeLabel]
            .filter(Boolean)
            .join(' · '),
        ),
      )
      row.append(info)
      if (foodOn) {
        const great = isGreat(bottle, state)
        row.append(
          el(
            'span',
            great ? 'tag tag--great' : 'tag',
            great ? `★ ${t('greatMatch')}` : t('goodMatch'),
          ),
        )
      }
      row.append(
        el(
          'span',
          'cellar__match-pos',
          `${rack?.name ?? ''}, ${bottle.position}`,
        ),
      )
      row.addEventListener('click', () => {
        this.select(bottle.id, `b${bottle.id}`)
        this.nodes.bottles
          .get(bottle.id)
          ?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
      })
      return row
    })
    // Rebuilding the rows drops keyboard focus; put it back on the same row.
    const focused = host.contains(document.activeElement)
      ? (document.activeElement as HTMLElement).dataset.itemId
      : undefined
    host.replaceChildren(summary, ...rows)
    ;(host as HTMLDetailsElement).open = open
    if (focused !== undefined) {
      rows.find((r) => r.dataset.itemId === focused)?.focus()
    }
  }

  // ---- bottle card and put sheet -----------------------------------------

  private renderDetail() {
    const host = $('detail')
    const picked = this.find(this.selectedId)
    const wanted = this.put !== null || picked !== undefined
    // While moving on a phone the card steps aside so every rack is reachable.
    const hide = this.movingId !== null && isPhone()
    if (!wanted || hide) {
      closeSheet(host)
      if (!wanted) {
        host.replaceChildren()
        this.detailKey = ''
      }
      return
    }
    // Refilling the sheet drops focus and typed text, so only do it when the
    // thing it shows changed.
    const key = this.put
      ? `put-${emptyKey(this.put.rack.id, this.put.row, this.put.column)}`
      : `bottle-${this.selectedId}`
    const isNew = key !== this.detailKey
    if (isNew) {
      this.detailKey = key
      if (this.put) {
        this.renderPut(host, this.put)
      } else if (picked) {
        this.placeCard(host, picked.rack)
        renderBottleCard(host, picked.bottle, picked.rack, {
          drink: () => this.mutate(`/bottles/${picked.bottle.id}/drink`),
          remove: () => this.mutate(`/bottles/${picked.bottle.id}/remove`),
          move: () => this.startMove(picked.bottle.id),
          close: () => this.closeDetail(),
        })
      }
    }
    if (!host.classList.contains('is-open')) {
      openSheet(host)
    }
    if (isNew) {
      this.revealAboveSheet(host)
    }
  }

  // On a phone the sheet covers the bottom of the screen: scroll the circle
  // the sheet is about to just above it (and below the top bar).
  private revealAboveSheet(host: HTMLElement) {
    if (!isPhone()) {
      return
    }
    const node = this.put
      ? this.nodes.empties.get(
          emptyKey(this.put.rack.id, this.put.row, this.put.column),
        )
      : this.nodes.bottles.get(this.selectedId as number)
    if (!node) {
      return
    }
    const topbar = document.querySelector('.topbar')
    node.style.scrollMarginBottom = `${host.offsetHeight + 16}px`
    node.style.scrollMarginTop = `${(topbar?.getBoundingClientRect().height ?? 0) + 16}px`
    node.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }

  // On desktop the card sits inline under the rack it belongs to.
  // On a phone it is fixed to the screen and stays outside the racks, which
  // go inert behind it.
  private placeCard(host: HTMLElement, rack: CellarRack) {
    const home = isPhone()
      ? $('cellar')
      : document.getElementById(`rack-${rack.id}`)
    if (home && host.parentElement !== home) {
      home.append(host)
    }
  }

  private select(id: number, openerKey: string) {
    this.selectedId = id
    this.movingId = null
    this.put = null
    this.opener = openerKey
    this.update()
  }

  private clickEmpty(rack: CellarRack, row: number, column: number) {
    if (this.movingId !== null) {
      void this.mutate(`/bottles/${this.movingId}/move`, {
        body: new URLSearchParams({
          rack_id: String(rack.id),
          row: String(row),
          col: String(column),
        }),
        focusKey: `b${this.movingId}`,
      })
      return
    }
    this.selectedId = null
    this.put = { rack, row, column }
    this.opener = `e${emptyKey(rack.id, row, column)}`
    this.placeCard($('detail'), rack)
    this.update()
  }

  private closeDetail() {
    this.selectedId = null
    this.movingId = null
    this.put = null
    this.update()
    this.restoreFocus()
  }

  private restoreFocus() {
    const key = this.opener
    this.opener = null
    if (key === null) {
      return
    }
    document
      .querySelector<HTMLElement>(`[data-key="${key}"]`)
      ?.focus({ preventScroll: true })
  }

  private renderPut(host: HTMLElement, put: Put) {
    this.placeCard(host, put.rack)
    const where = el(
      'p',
      'caption',
      `${put.rack.name} · Row ${put.row} · slot ${put.column}`,
    )
    const search = el('input')
    search.type = 'search'
    search.placeholder = t('searchWines')
    search.setAttribute('aria-label', t('searchWines'))
    const results = el('div', 'put__results')
    const cancel = button('btn btn--quiet', t('cancel'))
    cancel.addEventListener('click', () => this.closeDetail())
    let timer: number | undefined
    let latest = 0
    const run = async () => {
      const ticket = ++latest
      let found: { id: number; name: string; year: number | null }[] = []
      try {
        const res = await fetch(
          `/wines/search?q=${encodeURIComponent(search.value.trim())}`,
        )
        found = res.ok ? await res.json() : []
      } catch {
        found = []
      }
      if (ticket !== latest) {
        return
      }
      if (found.length === 0) {
        results.replaceChildren(el('em', '', t('noWines')))
        return
      }
      results.replaceChildren(
        ...found.map((wine) => {
          const pick = button(
            'btn btn--quiet',
            `${wine.name} ${wine.year ?? t('nonVintage')}`,
          )
          pick.addEventListener('click', () =>
            this.mutate('/bottles', {
              focusAt: put,
              body: new URLSearchParams({
                wine_id: String(wine.id),
                rack_id: String(put.rack.id),
                slots: JSON.stringify([[put.row, put.column]]),
              }),
            }),
          )
          return pick
        }),
      )
    }
    search.addEventListener('input', () => {
      window.clearTimeout(timer)
      timer = window.setTimeout(run, 200)
    })
    host.replaceChildren(
      sheetHandle(() => this.closeDetail()),
      sheetHead(t('putHere'), () => this.closeDetail()),
      where,
      search,
      results,
      cancel,
    )
    host.setAttribute('aria-label', t('putHere'))
    host.removeAttribute('aria-labelledby')
    void run()
  }

  // ---- move ----------------------------------------------------------------

  private startMove(id: number) {
    this.movingId = id
    this.update()
    $('move-bar').querySelector<HTMLElement>('button')?.focus()
  }

  private cancelMove() {
    this.movingId = null
    this.update()
    this.restoreFocus()
  }

  private renderMoveBar() {
    const bar = $('move-bar')
    const moving = this.find(this.movingId)
    bar.hidden = !moving
    document.body.classList.toggle('is-moving', !!moving)
    if (!moving) {
      bar.replaceChildren()
      return
    }
    const cancel = button('btn btn--quiet', t('cancel'))
    cancel.addEventListener('click', () => this.cancelMove())
    bar.replaceChildren(
      el('span', '', format(t('moveHint'), { name: moving.bottle.name })),
      cancel,
    )
  }

  // ---- talking to the server -------------------------------------------------

  // POST to a bottle route. The server answers with a toast fragment (with an
  // Undo button for drink and remove); the payload is fetched again either way.
  private async mutate(
    url: string,
    opts: { body?: URLSearchParams; focusKey?: string; focusAt?: Put } = {},
  ) {
    const { html } = await postAction(url, opts.body)
    showToast(html)
    this.selectedId = null
    this.movingId = null
    this.put = null
    await this.refresh()
    const undo = undoButton()
    const at = opts.focusAt
    const added = at
      ? this.racks
          .find((r) => r.id === at.rack.id)
          ?.bottles.find((b) => b.row === at.row && b.column === at.column)
      : undefined
    const key = added ? `b${added.id}` : (opts.focusKey ?? this.opener)
    this.opener = null
    const target =
      undo ??
      (key ? document.querySelector<HTMLElement>(`[data-key="${key}"]`) : null)
    target?.focus({ preventScroll: true })
  }

  async refresh() {
    try {
      const res = await fetch('/cellar/payload.json')
      if (res.ok) {
        this.racks = ((await res.json()) as Payload).racks
      }
    } catch {
      // keep drawing what we have
    }
    this.detailKey = ''
    this.render()
  }
}

function init() {
  const source = document.getElementById('cellar-data')
  if (!source?.textContent || !document.getElementById('cellar')) {
    return
  }
  new Cellar(JSON.parse(source.textContent) as Payload).render()
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init)
} else {
  init()
}
