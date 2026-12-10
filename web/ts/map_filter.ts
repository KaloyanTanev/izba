// Pure filter logic for the home page. An unknown colour (null) never
// matches an active colour chip.

export type MapWine = {
  id: number
  name: string
  year: number | null
  country: string
  countryName: string
  flag: string
  regionName: string
  typeKey: string
  /** "White · Semi-sweet": the type, plus the sweetness unless dry. */
  typeLabel: string
  colour: string | null
  styles: string[]
  producer: string
  grapes: string[]
  bottles: number
  slots: string[]
  finished: boolean
  thumb: string
  pin: [number, number] | null // [lon, lat]
}

export type MapFilter = {
  q: string
  types: Set<string>
  finished: boolean
}

export const COLOUR_CHIPS: ReadonlySet<string> = new Set([
  'red',
  'white',
  'rose',
  'orange',
])
export const STYLE_CHIPS: ReadonlySet<string> = new Set([
  'sparkling',
  'dessert',
  'fortified',
])

export function matchesSearch(w: MapWine, q: string): boolean {
  const needle = q.trim().toLowerCase()
  if (needle === '') {
    return true
  }
  const hay = [w.name, w.producer, w.regionName, ...w.grapes]
    .join('\n')
    .toLowerCase()
  return hay.includes(needle)
}

export function matchesType(w: MapWine, types: ReadonlySet<string>): boolean {
  const colours = [...types].filter((t) => COLOUR_CHIPS.has(t))
  const styles = [...types].filter((t) => STYLE_CHIPS.has(t))
  if (
    colours.length > 0 &&
    (w.colour === null || !colours.includes(w.colour))
  ) {
    return false
  }
  if (styles.length > 0 && !styles.some((s) => w.styles.includes(s))) {
    return false
  }
  return true
}

export function matches(w: MapWine, f: MapFilter): boolean {
  return (
    (f.finished || !w.finished) &&
    matchesSearch(w, f.q) &&
    matchesType(w, f.types)
  )
}

// The URL query string keeps q, types and finished; other keys (wine) stay.
export function filterToParams(f: MapFilter, base: URLSearchParams): string {
  const p = new URLSearchParams(base)
  const set = (k: string, v: string | null) => {
    if (v) {
      p.set(k, v)
    } else {
      p.delete(k)
    }
  }
  set('q', f.q.trim() || null)
  set('types', f.types.size > 0 ? [...f.types].join(',') : null)
  set('finished', f.finished ? '1' : null)
  const s = p.toString()
  return s ? `?${s}` : ''
}

export function filterFromParams(p: URLSearchParams): MapFilter {
  const known = new Set([...COLOUR_CHIPS, ...STYLE_CHIPS])
  const types = (p.get('types') ?? '').split(',').filter((t) => known.has(t))
  return {
    q: p.get('q') ?? '',
    types: new Set(types),
    finished: p.get('finished') === '1',
  }
}
