// Pure filter logic for the storage rack view. A null value is unknown and
// never matches an active filter that reads it.

export type TasteKey = 'body' | 'acidity' | 'tannin' | 'sweetness'

export type Bottle = {
  id: number
  row: number | null
  column: number | null
  position: string
  wineId: number
  url: string
  name: string
  year: number | null
  country: string | null
  countryName: string | null
  flag: string | null
  region: string | null
  regionName: string | null
  colour: string | null
  styles: string[]
  subtype: string | null
  typeLabel: string
  /** dry, semi_dry, semi_sweet or sweet; null when unknown. */
  sweetnessChip: string | null
  great: string[]
  good: string[]
  body: number | null
  acidity: number | null
  tannin: number | null
  sweetness: number | null
  barrelMonths: number | null
  bottleMonths: number | null
  barrelSource: string | null
  bottleSource: string | null
  servingTempMin: number | null
  servingTempMax: number | null
  decantMinutes: number | null
  drinkFrom: number | null
  drinkUntil: number | null
  opened: boolean
}

// Follow-up picks live under their parent: a picked type chip maps to the
// subtypes picked within it, a picked country to its regions, a picked food
// group to its foods; none picked = all of the parent.
export type FilterState = {
  types: Map<string, Set<string>>
  /** Picked sweetness chips; every one must hold, like the type chips. */
  sweetness: Set<string>
  countries: Map<string, Set<string>>
  food: Map<string, Set<string>>
  foodMode: 'any' | 'all'
  aged: boolean
  minBarrel: number
  minBottle: number
  ready: boolean
  taste: Partial<Record<TasteKey, number>>
  /** The foods of each group, from the payload; never changes. */
  readonly groupFoods: ReadonlyMap<string, readonly string[]>
}

export const COLOURS: ReadonlySet<string> = new Set([
  'red',
  'white',
  'rose',
  'orange',
])

export const TANNIC_COLOURS: ReadonlySet<string> = new Set(['red', 'orange'])

export function emptyFilterState(
  groupFoods: ReadonlyMap<string, readonly string[]> = new Map(),
): FilterState {
  return {
    types: new Map(),
    sweetness: new Set(),
    countries: new Map(),
    food: new Map(),
    foodMode: 'any',
    aged: false,
    minBarrel: 0,
    minBottle: 0,
    ready: false,
    taste: {},
    groupFoods,
  }
}

const copyPicks = (m: Map<string, Set<string>>) =>
  new Map([...m].map(([k, set]) => [k, new Set(set)]))

/** A copy that can be changed without touching s. */
export function cloneFilterState(s: FilterState): FilterState {
  return {
    ...s,
    types: copyPicks(s.types),
    sweetness: new Set(s.sweetness),
    countries: copyPicks(s.countries),
    food: copyPicks(s.food),
    taste: { ...s.taste },
  }
}

const sumSizes = (m: Map<string, Set<string>>) =>
  [...m.values()].reduce((n, set) => n + set.size, 0)

export function activeFilterCount(s: FilterState): number {
  return (
    s.types.size +
    sumSizes(s.types) +
    s.sweetness.size +
    s.countries.size +
    sumSizes(s.countries) +
    s.food.size +
    sumSizes(s.food) +
    (s.aged ? 1 : 0) +
    (s.aged && s.minBarrel > 0 ? 1 : 0) +
    (s.aged && s.minBottle > 0 ? 1 : 0) +
    (s.ready ? 1 : 0) +
    Object.keys(s.taste).length
  )
}

export function isActive(s: FilterState): boolean {
  return activeFilterCount(s) > 0
}

/** Each picked food, or a picked group with no foods picked, is one unit. */
export function foodUnits(s: FilterState): string[][] {
  const units: string[][] = []
  for (const [group, foods] of s.food) {
    if (foods.size > 0) {
      units.push(...[...foods].map((f) => [f]))
    } else {
      units.push([...(s.groupFoods.get(group) ?? [])])
    }
  }
  return units
}

function matchesFood(b: Bottle, s: FilterState): boolean {
  const units = foodUnits(s)
  if (units.length === 0) {
    return true
  }
  const paired = new Set([...b.great, ...b.good])
  const hit = (unit: string[]) => unit.some((food) => paired.has(food))
  return s.foodMode === 'all' ? units.every(hit) : units.some(hit)
}

function matchesPlace(b: Bottle, s: FilterState): boolean {
  if (s.countries.size === 0) {
    return true
  }
  const regions = b.country === null ? undefined : s.countries.get(b.country)
  if (regions === undefined) {
    return false
  }
  return regions.size === 0 || (b.region !== null && regions.has(b.region))
}

// Every picked type chip must hold: White + Sparkling is white sparkling
// wine, and White + Red matches nothing. Picked subtypes (how the wine was
// made) must hold too, and a wine is made one way only.
function matchesType(b: Bottle, s: FilterState): boolean {
  for (const [chip, subs] of s.types) {
    if (!(COLOURS.has(chip) ? b.colour === chip : b.styles.includes(chip))) {
      return false
    }
    for (const sub of subs) {
      if (b.subtype !== sub) {
        return false
      }
    }
  }
  return true
}

// A wine has one sweetness, so two picked chips match nothing.
function matchesSweetness(b: Bottle, s: FilterState): boolean {
  for (const chip of s.sweetness) {
    if (b.sweetnessChip !== chip) {
      return false
    }
  }
  return true
}

function atLeast(value: number | null, min: number): boolean {
  return min <= 0 || (value !== null && value >= min)
}

function matchesAging(b: Bottle, s: FilterState): boolean {
  if (!s.aged) {
    return true
  }
  if (b.barrelMonths === null || b.bottleMonths === null) {
    return false
  }
  if (b.barrelMonths + b.bottleMonths <= 0) {
    return false
  }
  return (
    atLeast(b.barrelMonths, s.minBarrel) && atLeast(b.bottleMonths, s.minBottle)
  )
}

// Ready to drink: inside the drinking window. A missing end is open; no
// window at all doesn't match.
function matchesReady(b: Bottle, s: FilterState, year: number): boolean {
  if (!s.ready) {
    return true
  }
  if (b.drinkFrom === null && b.drinkUntil === null) {
    return false
  }
  return (
    (b.drinkFrom === null || b.drinkFrom <= year) &&
    (b.drinkUntil === null || year <= b.drinkUntil)
  )
}

function matchesTaste(b: Bottle, s: FilterState): boolean {
  for (const [key, target] of Object.entries(s.taste) as [TasteKey, number][]) {
    if (key === 'tannin') {
      // Tannin only applies to red and orange wines; with an unknown colour
      // we can't tell, so the bottle doesn't match.
      if (b.colour === null) {
        return false
      }
      if (!TANNIC_COLOURS.has(b.colour)) {
        continue
      }
    }
    const value = b[key]
    if (value === null || Math.abs(value - target) > 1) {
      return false
    }
  }
  return true
}

export function matches(
  b: Bottle,
  s: FilterState,
  year = new Date().getFullYear(),
): boolean {
  return (
    matchesFood(b, s) &&
    matchesType(b, s) &&
    matchesSweetness(b, s) &&
    matchesPlace(b, s) &&
    matchesAging(b, s) &&
    matchesReady(b, s, year) &&
    matchesTaste(b, s)
  )
}

export function isGreat(b: Bottle, s: FilterState): boolean {
  return foodUnits(s).some((unit) => unit.some((f) => b.great.includes(f)))
}

// Great matches first, then by row and column; bottles without a slot last.
export function compareMatches(s: FilterState) {
  return (a: Bottle, b: Bottle): number => {
    const rank = (x: Bottle) => [
      isGreat(x, s) ? 0 : 1,
      x.row === null ? 1 : 0,
      x.row ?? 0,
      x.column ?? 0,
      x.id,
    ]
    const ra = rank(a)
    const rb = rank(b)
    for (let i = 0; i < ra.length; i++) {
      const diff = (ra[i] ?? 0) - (rb[i] ?? 0)
      if (diff !== 0) {
        return diff
      }
    }
    return 0
  }
}
