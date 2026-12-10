// Unit tests for the pure filter logic (no browser, no server).
import { expect, test } from '@playwright/test'
import {
  type Bottle,
  emptyFilterState,
  type FilterState,
  isGreat,
  matches,
} from '../web/ts/rack_filter'

const GROUPS = new Map<string, string[]>([
  ['meat', ['beef', 'lamb', 'pork']],
  ['fish', ['shellfish', 'lean_fish']],
])

function bottle(over: Partial<Bottle>): Bottle {
  return {
    id: 1, row: 1, column: 1, position: 'Row 1 · slot 1', wineId: 1, url: '/wines/1',
    name: 'Test', year: 2020, country: 'BG', countryName: 'Bulgaria', flag: null,
    region: 'vratsa', regionName: 'Vratsa', colour: 'red', styles: ['still'], subtype: null, typeLabel: 'Red', sweetnessChip: 'dry',
    great: [], good: [], body: 3, acidity: 3, tannin: 3, sweetness: 1,
    barrelMonths: null, bottleMonths: null, barrelSource: null, bottleSource: null,
    servingTempMin: null, servingTempMax: null, decantMinutes: null,
    drinkFrom: null, drinkUntil: null, opened: false,
    ...over,
  }
}

const state = (): FilterState => emptyFilterState(GROUPS)

test('a country alone matches the whole country; its regions narrow it', () => {
  const s = state()
  s.countries.set('BG', new Set())
  expect(matches(bottle({ region: 'vratsa' }), s)).toBe(true)
  expect(matches(bottle({ region: 'melnik' }), s)).toBe(true)
  expect(matches(bottle({ country: 'FR', region: 'bordeaux' }), s)).toBe(false)

  s.countries.get('BG')?.add('vratsa')
  expect(matches(bottle({ region: 'vratsa' }), s)).toBe(true)
  expect(matches(bottle({ region: 'melnik' }), s)).toBe(false)
  expect(matches(bottle({ region: null }), s)).toBe(false)
})

test('regions only narrow their own country', () => {
  const s = state()
  s.countries.set('BG', new Set(['vratsa']))
  s.countries.set('FR', new Set())
  expect(matches(bottle({ country: 'FR', region: 'bordeaux' }), s)).toBe(true)
  expect(matches(bottle({ country: 'BG', region: 'melnik' }), s)).toBe(false)
})

test('a food group alone matches any of its foods; picked foods narrow it', () => {
  const s = state()
  s.food.set('meat', new Set())
  expect(matches(bottle({ good: ['pork'] }), s)).toBe(true)
  expect(matches(bottle({ good: ['shellfish'] }), s)).toBe(false)

  s.food.get('meat')?.add('lamb')
  expect(matches(bottle({ good: ['pork'] }), s)).toBe(false)
  expect(matches(bottle({ great: ['lamb'] }), s)).toBe(true)
})

test('food any/all works over units: picked foods and whole groups', () => {
  const s = state()
  s.food.set('meat', new Set(['lamb']))
  s.food.set('fish', new Set())
  const lambOnly = bottle({ good: ['lamb'] })
  const lambAndFish = bottle({ good: ['lamb', 'lean_fish'] })
  expect(matches(lambOnly, s)).toBe(true)
  s.foodMode = 'all'
  expect(matches(lambOnly, s)).toBe(false)
  expect(matches(lambAndFish, s)).toBe(true)
})

test('isGreat counts a whole group', () => {
  const s = state()
  s.food.set('meat', new Set())
  expect(isGreat(bottle({ great: ['beef'] }), s)).toBe(true)
  expect(isGreat(bottle({ good: ['beef'] }), s)).toBe(false)
})

test('aged needs some aging; its minimums apply only while aged is on', () => {
  const s = state()
  s.minBarrel = 6
  expect(matches(bottle({ barrelMonths: 0, bottleMonths: 0 }), s)).toBe(true)
  s.aged = true
  expect(matches(bottle({ barrelMonths: 0, bottleMonths: 0 }), s)).toBe(false)
  expect(matches(bottle({ barrelMonths: 3, bottleMonths: 12 }), s)).toBe(false)
  expect(matches(bottle({ barrelMonths: 6, bottleMonths: 0 }), s)).toBe(true)
  expect(matches(bottle({ barrelMonths: null, bottleMonths: 12 }), s)).toBe(false)
})

test('ready to drink: inside the window, open ends allowed, no window no match', () => {
  const s = state()
  s.ready = true
  expect(matches(bottle({ drinkFrom: 2024, drinkUntil: 2030 }), s, 2026)).toBe(true)
  expect(matches(bottle({ drinkFrom: 2027, drinkUntil: 2030 }), s, 2026)).toBe(false)
  expect(matches(bottle({ drinkFrom: 2020, drinkUntil: 2025 }), s, 2026)).toBe(false)
  expect(matches(bottle({ drinkFrom: null, drinkUntil: 2026 }), s, 2026)).toBe(true)
  expect(matches(bottle({ drinkFrom: 2026, drinkUntil: null }), s, 2026)).toBe(true)
  expect(matches(bottle({}), s, 2026)).toBe(false)
})

test('a type chip alone matches the whole type; its subtypes narrow it', () => {
  const s = state()
  const petnat = bottle({ colour: 'orange', styles: ['sparkling'], subtype: 'petnat' })
  const prosecco = bottle({ colour: 'white', styles: ['sparkling'], subtype: 'tank' })
  s.types.set('sparkling', new Set())
  expect(matches(petnat, s)).toBe(true)
  expect(matches(prosecco, s)).toBe(true)
  expect(matches(bottle({}), s)).toBe(false)

  s.types.get('sparkling')?.add('petnat')
  expect(matches(petnat, s)).toBe(true)
  expect(matches(prosecco, s)).toBe(false)
  expect(matches(bottle({ styles: ['sparkling'] }), s)).toBe(false)
})

test('every type pick must hold, subtypes included', () => {
  const s = state()
  const clairet = bottle({ colour: 'rose', subtype: 'clairet' })
  const classic = bottle({ colour: 'rose', subtype: 'classic' })
  s.types.set('rose', new Set(['clairet']))
  expect(matches(clairet, s)).toBe(true)
  expect(matches(classic, s)).toBe(false)
  // A wine is made one way: two subtypes match nothing.
  s.types.get('rose')?.add('classic')
  expect(matches(clairet, s)).toBe(false)
  expect(matches(classic, s)).toBe(false)

  // White + Red: no wine is both.
  const wr = state()
  wr.types.set('white', new Set())
  wr.types.set('red', new Set())
  expect(matches(bottle({}), wr)).toBe(false)
  expect(matches(bottle({ colour: 'white' }), wr)).toBe(false)

  // White + Sparkling: white sparkling wines only.
  const ws = state()
  ws.types.set('white', new Set())
  ws.types.set('sparkling', new Set())
  expect(matches(bottle({ colour: 'white', styles: ['sparkling'] }), ws)).toBe(true)
  expect(matches(bottle({ colour: 'white', styles: ['still'] }), ws)).toBe(false)
  expect(matches(bottle({ colour: 'rose', styles: ['sparkling'] }), ws)).toBe(false)

  // Red + Dessert: red dessert wines only.
  const d = state()
  d.types.set('red', new Set())
  d.types.set('dessert', new Set(['ice_wine']))
  expect(matches(bottle({ styles: ['dessert'], subtype: 'ice_wine' }), d)).toBe(true)
  expect(matches(bottle({ colour: 'white', styles: ['dessert'], subtype: 'ice_wine' }), d)).toBe(false)
  expect(matches(bottle({ styles: ['dessert'], subtype: 'late_harvest' }), d)).toBe(false)
})

test('sweetness chips must all hold, and an unknown sweetness never matches', () => {
  const s = state()
  s.sweetness.add('semi_sweet')
  expect(matches(bottle({ sweetnessChip: 'semi_sweet' }), s)).toBe(true)
  expect(matches(bottle({ sweetnessChip: 'dry' }), s)).toBe(false)
  expect(matches(bottle({ sweetnessChip: null }), s)).toBe(false)
  s.sweetness.add('sweet')
  expect(matches(bottle({ sweetnessChip: 'semi_sweet' }), s)).toBe(false)
})
