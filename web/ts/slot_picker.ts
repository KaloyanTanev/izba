// The rack slot picker of the wine form and the map panel. The chosen slots
// are kept in the hidden #slots input as JSON [[row, column], ...].
import { button, el } from './dom'
import { rowLength } from './rack_grid'

type Cell = { row: number; column: number; state: string }
type Rack = {
  id: number | string
  name: string
  rows: number
  columns: number
  staggered?: boolean
  cells: Cell[]
}

const key = (row: number, column: number): string => `${row},${column}`

function parseRacks(raw: string | undefined): Rack[] {
  try {
    const racks: unknown = JSON.parse(raw ?? '[]')
    return Array.isArray(racks) ? (racks as Rack[]) : []
  } catch {
    return []
  }
}

function parseSlots(raw: string): [number, number][] {
  try {
    const slots: unknown = JSON.parse(raw)
    if (!Array.isArray(slots)) {
      return []
    }
    return slots.filter(
      (s): s is [number, number] =>
        Array.isArray(s) &&
        s.length === 2 &&
        Number.isInteger(s[0]) &&
        Number.isInteger(s[1]),
    )
  } catch {
    return []
  }
}

export function initSlotPicker(root: ParentNode = document): void {
  const picker = root.querySelector<HTMLElement>('#slot-picker')
  const select = root.querySelector<HTMLSelectElement>('#slot-rack')
  const table = root.querySelector<HTMLTableElement>('#slot-table')
  const input = root.querySelector<HTMLInputElement>('#slots')
  if (!picker || !select || !table || !input) {
    return
  }
  const count = root.querySelector<HTMLElement>('#slot-count')
  const quantity = root.querySelector<HTMLInputElement>('#slot-quantity')
  const autofill = root.querySelector<HTMLButtonElement>('#slot-autofill')

  const racks = parseRacks(picker.dataset.racks)
  const picked = new Set<string>()
  let rack: Rack | undefined
  let buttons = new Map<string, HTMLButtonElement>()
  let occupied = new Set<string>()

  for (const r of racks) {
    const option = el('option', '', r.name)
    option.value = String(r.id)
    select.append(option)
  }
  const wanted = select.dataset.selected
  if (wanted && racks.some((r) => String(r.id) === wanted)) {
    select.value = wanted
  }

  function sync(): void {
    const pairs = [...picked].map((k) => k.split(',').map(Number))
    // Reading order, so the posted value does not depend on click order.
    pairs.sort((a, b) => a[0] - b[0] || a[1] - b[1])
    if (input) {
      input.value = JSON.stringify(pairs)
    }
    if (count) {
      count.textContent = `${picked.size} ${picked.size === 1 ? 'bottle' : 'bottles'} selected`
    }
    for (const [k, b] of buttons) {
      b.classList.toggle('slots__slot--picked', picked.has(k))
    }
  }

  function draw(): void {
    picked.clear()
    buttons = new Map()
    occupied = new Set()
    rack = racks.find((r) => String(r.id) === select?.value)
    table?.replaceChildren()
    if (!rack || !table) {
      sync()
      return
    }
    for (const c of rack.cells ?? []) {
      if (c.state === 'occupied') {
        occupied.add(key(c.row, c.column))
      }
    }
    const head = el('tr')
    head.append(el('th'))
    for (let c = 1; c <= rack.columns; c++) {
      head.append(el('th', '', String(c)))
    }
    const thead = el('thead')
    thead.append(head)
    const tbody = el('tbody')
    for (let r = 1; r <= rack.rows; r++) {
      // A short row of a staggered rack sits half a slot to the right.
      const length = rowLength(rack, r)
      const tr = el('tr', length < rack.columns ? 'slots__row--short' : '')
      tr.append(el('th', '', String(r)))
      for (let c = 1; c <= length; c++) {
        const k = key(r, c)
        const cell = button('slots__slot', '')
        cell.dataset.key = k
        if (occupied.has(k)) {
          cell.classList.add('slots__slot--taken')
          cell.disabled = true
        } else {
          cell.addEventListener('click', () => {
            if (!picked.delete(k)) {
              picked.add(k)
            }
            sync()
          })
        }
        buttons.set(k, cell)
        const td = el('td')
        td.append(cell)
        tr.append(td)
      }
      tbody.append(tr)
    }
    table.append(thead, tbody)
    sync()
  }

  function fill(): void {
    if (!rack) {
      return
    }
    const n = Number(quantity?.value)
    const want = Number.isFinite(n) && n > 0 ? Math.floor(n) : 1
    picked.clear()
    // buttons holds the rack's slots in reading order.
    for (const k of buttons.keys()) {
      if (picked.size >= want) {
        break
      }
      if (!occupied.has(k)) {
        picked.add(k)
      }
    }
    sync()
  }

  select.addEventListener('change', draw)
  autofill?.addEventListener('click', fill)

  const previous = parseSlots(input.value)
  draw()
  for (const [r, c] of previous) {
    const k = key(r, c)
    if (buttons.has(k) && !occupied.has(k)) {
      picked.add(k)
    }
  }
  sync()
}
