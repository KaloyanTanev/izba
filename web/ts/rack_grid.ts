// One rack as a grid of circles: a column-number row on top, a sticky
// row-number column on the left. Every occupied circle looks the same; the
// wine type never sets a colour.

import { button, el, t } from './dom'
import type { Bottle } from './rack_filter'

export type CellarBottle = Bottle & { thumb: string }

export type CellarRack = {
  id: number
  name: string
  location: string
  rows: number
  columns: number
  staggered: boolean
  foodCategories: [string, string][]
  foodGroups: { code: string; label: string; foods: string[] }[]
  typeChips: [string, string][]
  sweetnessChips: [string, string][]
  typeSubtypes: Record<string, [string, string][]>
  agingSources: Record<string, string>
  bottles: CellarBottle[]
}

export type GridHandlers = {
  onBottle: (bottle: CellarBottle, rack: CellarRack) => void
  onEmpty: (rack: CellarRack, row: number, column: number) => void
}

export type GridNodes = {
  bottles: Map<number, HTMLButtonElement>
  // Keyed `${rackId}-${row}-${column}`.
  empties: Map<string, HTMLButtonElement>
}

export const emptyKey = (rackId: number, row: number, column: number) =>
  `${rackId}-${row}-${column}`

// The size of a rack. In a staggered rack the bottom row is full and the rows
// above it alternate one slot short, full, ... (as Rack.RowLength in Go).
export type RackShape = { rows: number; columns: number; staggered?: boolean }

export function rowLength(rack: RackShape, row: number): number {
  return rack.staggered && (rack.rows - row) % 2 === 1
    ? rack.columns - 1
    : rack.columns
}

export function capacity(rack: RackShape): number {
  let n = 0
  for (let row = 1; row <= rack.rows; row++) {
    n += rowLength(rack, row)
  }
  return n
}

// "4 rows × 7", or "4 rows × 7, staggered".
export function shapeText(rack: RackShape): string {
  return `${rack.rows} rows × ${rack.columns}${rack.staggered ? ', staggered' : ''}`
}

export function yearText(bottle: Bottle): string {
  return bottle.year === null ? t('nonVintage') : String(bottle.year)
}

export function buildGrid(
  rack: CellarRack,
  handlers: GridHandlers,
  nodes: GridNodes,
): HTMLElement {
  const grid = el('div', 'rack-grid')
  grid.style.setProperty('--cols', String(rack.columns))
  const byPosition = new Map<string, CellarBottle>()
  for (const bottle of rack.bottles) {
    if (bottle.row !== null && bottle.column !== null) {
      byPosition.set(`${bottle.row}-${bottle.column}`, bottle)
    }
  }
  grid.append(el('div', 'rack-grid__axis rack-grid__axis--corner'))
  for (let column = 1; column <= rack.columns; column++) {
    grid.append(el('div', 'rack-grid__axis', String(column)))
  }
  for (let row = 1; row <= rack.rows; row++) {
    grid.append(el('div', 'rack-grid__axis rack-grid__axis--row', String(row)))
    // A short row sits half a slot to the right, in the gaps of the row below.
    const short = rowLength(rack, row) < rack.columns
    const slotClass = short ? 'slot slot--shifted' : 'slot'
    for (let column = 1; column <= rowLength(rack, row); column++) {
      const bottle = byPosition.get(`${row}-${column}`)
      if (bottle) {
        const node = button(slotClass, '')
        node.dataset.key = `b${bottle.id}`
        node.setAttribute(
          'aria-label',
          `${bottle.name} ${yearText(bottle)}, ${rack.name}, ${bottle.position}`,
        )
        node.addEventListener('click', () => handlers.onBottle(bottle, rack))
        nodes.bottles.set(bottle.id, node)
        grid.append(node)
      } else {
        const node = button(`${slotClass} slot--empty`, '')
        const key = emptyKey(rack.id, row, column)
        node.dataset.key = `e${key}`
        node.setAttribute(
          'aria-label',
          `${t('emptySlot')}, ${rack.name}, Row ${row} · slot ${column}`,
        )
        node.addEventListener('click', () =>
          handlers.onEmpty(rack, row, column),
        )
        nodes.empties.set(key, node)
        grid.append(node)
      }
    }
    if (short) {
      grid.append(el('div')) // keeps the next row in step
    }
  }
  return grid
}
