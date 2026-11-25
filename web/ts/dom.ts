// Small DOM helpers and the English UI copy of the Cellar page.

export const STRINGS: Record<string, string> = {
  filterCount: '{n} of {total} bottles',
  matchingBottles: 'Matching bottles ({n})',
  noMatches: 'No bottles match these filters',
  unknown: 'Unknown',
  opened: 'Opened',
  greatMatch: 'great match',
  goodMatch: 'good match',
  type: 'Type',
  country: 'Country',
  regionsIn: 'Regions in {name} (optional)',
  food: 'Food',
  kindsOf: 'Kinds of {name} (optional)',
  matchMode: 'Match',
  foodAny: 'any of them',
  foodAll: 'all of them',
  aging: 'Aging',
  aged: 'Aged',
  readyToDrink: 'Ready to drink',
  agedAtLeast: 'At least (optional)',
  agedMin: 'At least this long in the {name}',
  barrel: 'barrel',
  bottle: 'bottle',
  months: '{n} mo',
  anyLength: 'any',
  tasteHint: 'Rough match (±1). Tannin only counts for red and orange wines.',
  body: 'Body',
  acidity: 'Acidity',
  tannin: 'Tannin',
  sweetness: 'Sweetness',
  light: 'Light',
  bold: 'Bold',
  soft: 'Soft',
  acidic: 'Acidic',
  smooth: 'Smooth',
  tannic: 'Tannic',
  dry: 'Dry',
  sweet: 'Sweet',
  clearAll: 'Clear all',
  nonVintage: 'NV',
  greatWith: 'Great with',
  goodWith: 'Good with',
  serving: 'Serving',
  servingRange: '{low}–{high} °C',
  servingTemp: '{temp} °C',
  decanting: 'Decanting',
  decantMinutes: '{n} min',
  noDecanting: 'No decanting',
  drinkingWindow: 'Drinking window',
  drinkRange: '{from}–{until}',
  drinkFrom: 'from {year}',
  drinkUntil: 'until {year}',
  barrelAging: 'Barrel aging',
  bottleAging: 'Bottle aging',
  notAged: 'Not aged',
  taste: 'Taste',
  tasteValue: '{value}/5',
  viewWine: 'View wine',
  moreAbout: 'More about this wine',
  drank: 'Drank it',
  remove: 'Remove',
  move: 'Move',
  cancel: 'Cancel',
  close: 'Close',
  moveHint: 'Tap an empty slot to move {name}.',
  putHere: 'Put a bottle here',
  searchWines: 'Search your wines',
  target: '{name} target',
  noWines: 'No wines found',
  emptySlot: 'Empty',
}

export function t(key: string): string {
  return STRINGS[key] ?? key
}

export function format(
  template: string,
  values: Record<string, string | number>,
) {
  return template.replace(/\{(\w+)\}/g, (placeholder, key: string) =>
    key in values ? String(values[key]) : placeholder,
  )
}

export function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className = '',
  text = '',
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag)
  if (className) {
    node.className = className
  }
  if (text) {
    node.textContent = text
  }
  return node
}

export function button(className: string, text: string): HTMLButtonElement {
  const node = el('button', className, text)
  node.type = 'button'
  return node
}
