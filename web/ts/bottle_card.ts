// The bottle card: name, thumbnail, region, position, pairings and the
// actions. It fills the #detail sheet.

import { button, el, format, t } from './dom'
import { TANNIC_COLOURS, type TasteKey } from './rack_filter'
import type { CellarBottle, CellarRack } from './rack_grid'
import { yearText } from './rack_grid'
import { closeButton, sheetHandle } from './sheet'

export type CardActions = {
  drink: () => void
  remove: () => void
  move: () => void
  close: () => void
}

const TASTE_KEYS: TasteKey[] = ['body', 'acidity', 'tannin', 'sweetness']

export function countryText(bottle: CellarBottle): string {
  const name = bottle.countryName ?? bottle.country ?? t('unknown')
  return bottle.flag ? `${bottle.flag} ${name}` : name
}

export function renderBottleCard(
  host: HTMLElement,
  bottle: CellarBottle,
  rack: CellarRack,
  actions: CardActions,
) {
  const top = el('div', 'bottle-card__top')
  if (bottle.thumb) {
    const img = el('img', 'bottle-card__thumb')
    img.src = bottle.thumb
    img.alt = ''
    img.loading = 'lazy'
    top.append(img)
  }
  const title = el('div', 'bottle-card__title')
  const name = el(
    'h3',
    'bottle-card__name',
    `${bottle.name} ${yearText(bottle)}`,
  )
  name.id = 'bottle-card-name'
  const region = bottle.regionName ?? countryText(bottle)
  const meta = [region, `${rack.name}, ${bottle.position.toLowerCase()}`]
  if (bottle.opened) {
    meta.push(t('opened'))
  }
  title.append(name, el('p', 'caption', meta.join(' · ')))
  top.append(title, closeButton(actions.close))

  const pairings = el('dl', 'bottle-card__fields')
  field(pairings, t('greatWith'), tags(bottle.great, rack, 'great'))
  field(pairings, t('goodWith'), tags(bottle.good, rack, 'good'))

  const more = el('details', 'bottle-card__more')
  more.append(el('summary', '', t('moreAbout')))
  const fields = el('dl', 'bottle-card__fields')
  field(fields, t('serving'), servingText(bottle))
  field(fields, t('decanting'), decantText(bottle))
  field(fields, t('drinkingWindow'), drinkWindowText(bottle))
  field(
    fields,
    t('barrelAging'),
    agingText(bottle.barrelMonths, bottle.barrelSource, rack),
  )
  field(
    fields,
    t('bottleAging'),
    agingText(bottle.bottleMonths, bottle.bottleSource, rack),
  )
  field(fields, t('taste'), tasteText(bottle), true)
  more.append(fields)

  const bar = el('div', 'bottle-card__actions')
  const drank = button('btn btn--primary', t('drank'))
  drank.addEventListener('click', actions.drink)
  const move = button('btn btn--quiet', t('move'))
  move.addEventListener('click', actions.move)
  const remove = button('btn btn--quiet', t('remove'))
  remove.addEventListener('click', actions.remove)
  const view = el('a', 'btn btn--quiet', t('viewWine'))
  view.href = bottle.url
  bar.append(drank, move, remove, view)

  host.replaceChildren(sheetHandle(actions.close), top, pairings, bar, more)
  host.setAttribute('aria-labelledby', 'bottle-card-name')
}

function field(
  list: HTMLElement,
  label: string,
  value: Node | string,
  wide = false,
) {
  const wrap = el('div', wide ? 'bottle-card__field--wide' : '')
  const dd = el('dd')
  dd.append(value)
  wrap.append(el('dt', '', label), dd)
  list.append(wrap)
}

function tags(keys: string[], rack: CellarRack, strength: 'great' | 'good') {
  if (keys.length === 0) {
    return document.createTextNode(t('unknown'))
  }
  const labels = new Map(rack.foodCategories)
  const wrap = document.createDocumentFragment()
  for (const key of keys) {
    wrap.append(el('span', `tag tag--${strength}`, labels.get(key) ?? key))
  }
  return wrap
}

function servingText(b: CellarBottle): string {
  const low = b.servingTempMin
  const high = b.servingTempMax
  if (low !== null && high !== null && low !== high) {
    return format(t('servingRange'), { low, high })
  }
  const temp = low ?? high
  return temp === null ? t('unknown') : format(t('servingTemp'), { temp })
}

function decantText(b: CellarBottle): string {
  if (b.decantMinutes === null) {
    return t('unknown')
  }
  return b.decantMinutes === 0
    ? t('noDecanting')
    : format(t('decantMinutes'), { n: b.decantMinutes })
}

function drinkWindowText(b: CellarBottle): string {
  if (b.drinkFrom !== null && b.drinkUntil !== null) {
    return format(t('drinkRange'), { from: b.drinkFrom, until: b.drinkUntil })
  }
  if (b.drinkFrom !== null) {
    return format(t('drinkFrom'), { year: b.drinkFrom })
  }
  if (b.drinkUntil !== null) {
    return format(t('drinkUntil'), { year: b.drinkUntil })
  }
  return t('unknown')
}

function agingText(
  months: number | null,
  source: string | null,
  rack: CellarRack,
): string {
  if (months === null) {
    return t('unknown')
  }
  const text = months === 0 ? t('notAged') : format(t('months'), { n: months })
  const sourceLabel = source ? rack.agingSources[source] : undefined
  return sourceLabel ? `${text} (${sourceLabel})` : text
}

function tasteText(b: CellarBottle): string {
  // Tannin is hidden for known non-tannic colours but shown (usually as
  // Unknown) when the colour is unknown, since the tannin filter reads it.
  const tannic = b.colour === null || TANNIC_COLOURS.has(b.colour)
  return TASTE_KEYS.filter((key) => key !== 'tannin' || tannic)
    .map((key) => {
      const value = b[key]
      const shown =
        value === null ? t('unknown') : format(t('tasteValue'), { value })
      return `${t(key)} ${shown}`
    })
    .join(' · ')
}
