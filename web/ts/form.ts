import { initPointPicker } from './point_picker'
import { initSlotPicker } from './slot_picker'
import { initTom } from './tom'

// The free-text region is hidden for countries that have PDO regions.
function initRegionToggle(): void {
  const country = document.getElementById('country') as HTMLSelectElement | null
  const pdo = document.getElementById('pdo-field')
  const free = document.getElementById('free-region')
  if (!country || !pdo || !free) {
    return
  }
  const pdoCountries = (pdo.dataset.pdoCountries ?? '').split(' ')
  const update = () => {
    const has = pdoCountries.includes(country.value)
    free.classList.toggle('hidden', has)
    pdo.classList.toggle('hidden', !has && country.value !== '')
  }
  country.addEventListener('change', update)
  update()
}

// "Made as" offers only the subtypes of the chosen colour and style, and is
// hidden when they have none; a hidden pick is cleared, and with nothing
// picked the default (data-default: classic for a rosé) is. Chip clicks also
// move the is-on state, for browsers without :has().
function initTypeChips(): void {
  const form = document.querySelector<HTMLFormElement>('.wine-form')
  const field = document.getElementById('subtype-field')
  if (!form || !field) {
    return
  }
  const picked = (name: string) =>
    form.querySelector<HTMLInputElement>(`input[name="${name}"]:checked`)
      ?.value ?? ''
  const update = () => {
    const style = picked('style')
    const colour = picked('colour')
    let any = false
    for (const chip of field.querySelectorAll<HTMLElement>('.choice-chip')) {
      const mine =
        chip.dataset.style === style &&
        (!chip.dataset.colour || chip.dataset.colour === colour)
      chip.hidden = !mine
      const input = chip.querySelector('input')
      if (!mine && input) input.checked = false
      any ||= mine
    }
    if (!picked('subtype')) {
      const fallback = field.querySelector<HTMLInputElement>(
        '.choice-chip[data-default]:not([hidden]) input',
      )
      if (fallback) fallback.checked = true
    }
    field.classList.toggle('hidden', !any)
    for (const chip of form.querySelectorAll<HTMLElement>('.choice-chip')) {
      chip.classList.toggle(
        'is-on',
        chip.querySelector('input')?.checked ?? false,
      )
    }
  }
  form.addEventListener('change', (e) => {
    if ((e.target as HTMLElement).closest('.choice-field')) update()
  })
  update()
}

// Each food chip cycles none, good, great and writes the value into the
// hidden input in front of it, so the POST is the same as with a select.
const PAIRING_STEPS = ['', 'good', 'great']

function initPairings(): void {
  for (const chip of document.querySelectorAll<HTMLButtonElement>(
    '.pairing-chip',
  )) {
    const input = chip.previousElementSibling as HTMLInputElement | null
    const mark = chip.querySelector('.pairing-chip__mark')
    if (!input) continue
    chip.addEventListener('click', () => {
      const next =
        PAIRING_STEPS[(PAIRING_STEPS.indexOf(input.value) + 1) % 3] ?? ''
      input.value = next
      chip.classList.toggle('pairing-chip--good', next === 'good')
      chip.classList.toggle('pairing-chip--great', next === 'great')
      chip.setAttribute('aria-pressed', next ? 'true' : 'false')
      chip.setAttribute(
        'aria-label',
        `${chip.dataset.label}: ${next || 'not set'}`,
      )
      if (mark) mark.textContent = next
    })
  }
}

function init(): void {
  initPairings()
  initTom()
  initRegionToggle()
  initTypeChips()
  initPointPicker()
  initSlotPicker()
}

if (document.readyState === 'loading') {
  document.addEventListener('DOMContentLoaded', init)
} else {
  init()
}
