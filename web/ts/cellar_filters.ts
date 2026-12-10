// The filter card of the Cellar page: one line per kind of filter (Type,
// Sweetness, Country, Food, Aging, Taste). A follow-up opens indented under what it
// refines: the regions of a picked country, the foods of a picked group, the
// "at least" months of Aged, the slider of a picked taste scale. Every tap
// filters at once. Matching itself is rack_filter.ts.
//
// The card is built once per payload; a change only re-syncs it (classes,
// `hidden`, values), so focus and a dragged slider survive.
//
// A chip that is off greys out (and can't be tapped) when picking it would
// leave no bottle to show, given the other picks. Countries and foods in
// "any of them" mode add up, so such a chip is judged on its own with the
// other lines' picks: with Bulgaria picked, France greys out when no French
// bottle fits. Type and sweetness picks all must hold, so they are judged
// together.

import { button, el, format, t } from './dom'
import {
  cloneFilterState,
  emptyFilterState,
  type FilterState,
  foodUnits,
  isActive,
  matches,
  type TasteKey,
} from './rack_filter'
import type { CellarBottle, CellarRack } from './rack_grid'

const TASTE_SCALES: [TasteKey, string, string][] = [
  ['body', 'light', 'bold'],
  ['acidity', 'soft', 'acidic'],
  ['tannin', 'smooth', 'tannic'],
]
const TASTE_DEFAULT = 3

// A parent chip (a country, a food group) and the optional child chips that
// open under it once it's picked; `heading` labels that follow-up.
type Parent = {
  key: string
  label: string
  heading: string
  children: [string, string][]
}

export class Filters {
  state: FilterState = emptyFilterState()
  private syncers: (() => void)[] = []
  private bottles: CellarBottle[] = []
  private readonly status = el('p', 'filter-status')
  private readonly count = el('span', 'filter-status__count')

  constructor(private readonly onChange: () => void) {
    const clear = button('btn btn--quiet filter-status__clear', t('clearAll'))
    clear.addEventListener('click', () => {
      this.state = emptyFilterState(this.state.groupFoods)
      this.onChange()
    })
    this.status.append(this.count, clear)
  }

  get active(): boolean {
    return isActive(this.state)
  }

  /** Re-reads the state into every control. */
  sync(hits: number, total: number) {
    for (const sync of this.syncers) {
      sync()
    }
    this.status.hidden = !this.active
    this.count.textContent = format(t('filterCount'), { n: hits, total })
  }

  /** Builds the card into `host` for these racks; keeps what still applies. */
  build(host: HTMLElement, racks: CellarRack[]) {
    this.syncers = []
    this.bottles = racks.flatMap((r) => r.bottles)
    const first = racks[0]
    if (this.state.groupFoods.size === 0 && first) {
      const groupFoods = new Map(first.foodGroups.map((g) => [g.code, g.foods]))
      this.state = { ...this.state, groupFoods }
    }
    const card = el('div', 'filter-card')
    card.append(
      this.typeLine(first),
      this.sweetnessLine(first),
      this.countryLine(racks.flatMap((r) => r.bottles)),
      this.foodLine(first),
      this.agingLine(),
      this.tasteLine(),
    )
    host.replaceChildren(card, this.status)
  }

  // ---- building blocks ----------------------------------------------------

  private line(name: string, ...content: Node[]): HTMLElement {
    const node = el('div', 'filter-line')
    const body = el('div', 'filter-line__body')
    body.append(...content)
    node.append(el('span', 'filter-line__name', name), body)
    return node
  }

  /** A follow-up block, shown only while `visible()` holds. Inside a chip
   * row it takes the full width, so it opens right under its chip. */
  private sub(label: string, visible: () => boolean, ...content: Node[]) {
    const node = el('div', 'filter-sub')
    if (label) {
      node.append(el('p', 'filter-sub__label', label))
    }
    node.append(...content)
    this.syncers.push(() => {
      node.hidden = !visible()
    })
    return node
  }

  private chipRow(...chips: HTMLElement[]): HTMLElement {
    const row = el('div', 'filter-chips')
    row.append(...chips)
    return row
  }

  /** Whether any bottle would still show after `change`, which edits
   * this.state; it runs on a copy, so the real state is untouched. */
  private wouldShow(change: () => void): boolean {
    const real = this.state
    this.state = cloneFilterState(real)
    try {
      change()
      const after = this.state
      return this.bottles.some((b) => matches(b, after))
    } finally {
      this.state = real
    }
  }

  /** `possible` says whether picking the chip leaves anything to show; by
   * default it tries the toggle. */
  private chip(
    label: string,
    on: () => boolean,
    toggle: () => void,
    possible = () => this.wouldShow(toggle),
  ) {
    const chip = button('chip', label)
    chip.addEventListener('click', () => {
      toggle()
      this.onChange()
    })
    this.syncers.push(() => {
      const isOn = on()
      chip.setAttribute('aria-pressed', String(isOn))
      chip.classList.toggle('is-on', isOn)
      chip.disabled = !isOn && !possible()
    })
    return chip
  }

  /** Parent chips over a map of parent -> picked children; each parent
   * with children is followed by its follow-up of child chips. `addsUp`
   * says whether two parents' picks widen each other (any of them); a chip
   * is then judged without the picks it would widen. */
  private nested(
    parents: Parent[],
    picked: () => Map<string, Set<string>>,
    addsUp: (a: string, b: string) => boolean = () => true,
  ): HTMLElement {
    // Whether anything shows with this parent (and child) alone among the
    // picks it adds up with.
    const alone = (parent: string, child?: string) =>
      this.wouldShow(() => {
        const map = picked()
        const siblings = map.get(parent) ?? new Set<string>()
        // Children of one parent add up exactly when parents do.
        const together = addsUp(parent, parent)
        for (const key of [...map.keys()]) {
          if (addsUp(key, parent)) {
            map.delete(key)
          }
        }
        const children = together ? new Set<string>() : siblings
        if (child !== undefined) {
          children.add(child)
        }
        map.set(parent, children)
      })
    return this.chipRow(
      ...parents.flatMap((p) => {
        const chip = this.chip(
          p.label,
          () => picked().has(p.key),
          () => {
            if (!picked().delete(p.key)) {
              picked().set(p.key, new Set())
            }
          },
          () => alone(p.key),
        )
        if (p.children.length === 0) {
          return [chip]
        }
        const children = this.chipRow(
          ...p.children.map(([key, label]) =>
            this.chip(
              label,
              () => picked().get(p.key)?.has(key) ?? false,
              () => {
                const set = picked().get(p.key)
                if (set && !set.delete(key)) {
                  set.add(key)
                }
              },
              () => alone(p.key, key),
            ),
          ),
        )
        return [chip, this.sub(p.heading, () => picked().has(p.key), children)]
      }),
    )
  }

  // ---- the six lines ------------------------------------------------------

  private typeLine(rack: CellarRack | undefined): HTMLElement {
    const parents = (rack?.typeChips ?? []).map(
      ([key, label]): Parent => ({
        key,
        label,
        heading: format(t('kindsOf'), { name: label.toLowerCase() }),
        children: rack?.typeSubtypes[key] ?? [],
      }),
    )
    // Every type pick must hold, so none of them add up.
    return this.line(
      t('type'),
      this.nested(
        parents,
        () => this.state.types,
        () => false,
      ),
    )
  }

  private sweetnessLine(rack: CellarRack | undefined): HTMLElement {
    return this.line(
      t('sweetness'),
      this.chipRow(
        ...(rack?.sweetnessChips ?? []).map(([key, label]) =>
          this.chip(
            label,
            () => this.state.sweetness.has(key),
            () => {
              if (!this.state.sweetness.delete(key)) {
                this.state.sweetness.add(key)
              }
            },
          ),
        ),
      ),
    )
  }

  private countryLine(bottles: CellarBottle[]): HTMLElement {
    const countries = new Map<
      string,
      { name: string; flag: string; regions: Map<string, string> }
    >()
    for (const b of bottles) {
      if (!b.country) {
        continue
      }
      const entry = countries.get(b.country) ?? {
        name: b.countryName ?? b.country,
        flag: b.flag ?? '',
        regions: new Map(),
      }
      if (b.region) {
        entry.regions.set(b.region, b.regionName ?? b.region)
      }
      countries.set(b.country, entry)
    }
    // A chip vanishes when its last bottle is drunk; a filter on it must
    // too, or the Cellar would stay filtered by something nobody can untick.
    for (const [code, regions] of this.state.countries) {
      const entry = countries.get(code)
      if (!entry) {
        this.state.countries.delete(code)
        continue
      }
      for (const region of [...regions]) {
        if (!entry.regions.has(region)) {
          regions.delete(region)
        }
      }
    }
    const parents = [...countries]
      .sort((a, b) => a[1].name.localeCompare(b[1].name))
      .map(
        ([key, c]): Parent => ({
          key,
          label: `${c.flag} ${c.name}`.trim(),
          heading: format(t('regionsIn'), { name: c.name }),
          children: [...c.regions].sort((a, b) => a[1].localeCompare(b[1])),
        }),
      )
    return this.line(
      t('country'),
      this.nested(parents, () => this.state.countries),
    )
  }

  private foodLine(rack: CellarRack | undefined): HTMLElement {
    const labels = new Map(rack?.foodCategories ?? [])
    const parents = (rack?.foodGroups ?? []).map(
      (g): Parent => ({
        key: g.code,
        label: g.label,
        heading: format(t('kindsOf'), { name: g.label.toLowerCase() }),
        children: g.foods.map((f): [string, string] => [f, labels.get(f) ?? f]),
      }),
    )
    const mode = this.chipRow(
      ...(['any', 'all'] as const).map((m) =>
        this.chip(
          t(m === 'any' ? 'foodAny' : 'foodAll'),
          () => this.state.foodMode === m,
          () => {
            this.state.foodMode = m
          },
        ),
      ),
    )
    return this.line(
      t('food'),
      // In "all of them" mode every food is one more condition.
      this.nested(
        parents,
        () => this.state.food,
        () => this.state.foodMode === 'any',
      ),
      this.sub(t('matchMode'), () => foodUnits(this.state).length > 1, mode),
    )
  }

  private agingLine(): HTMLElement {
    const chips = this.chipRow(
      this.chip(
        t('aged'),
        () => this.state.aged,
        () => {
          this.state.aged = !this.state.aged
        },
      ),
      this.sub(
        t('agedAtLeast'),
        () => this.state.aged,
        this.monthsSlider(t('barrel'), 36, 3, 'minBarrel'),
        this.monthsSlider(t('bottle'), 60, 6, 'minBottle'),
      ),
      this.chip(
        t('readyToDrink'),
        () => this.state.ready,
        () => {
          this.state.ready = !this.state.ready
        },
      ),
    )
    return this.line(t('aging'), chips)
  }

  private monthsSlider(
    label: string,
    max: number,
    step: number,
    key: 'minBarrel' | 'minBottle',
  ): HTMLElement {
    const row = el('label', 'filter-slider')
    const range = el('input')
    range.type = 'range'
    range.min = '0'
    range.max = String(max)
    range.step = String(step)
    range.setAttribute('aria-label', format(t('agedMin'), { name: label }))
    const value = el('span', 'filter-slider__end')
    range.addEventListener('input', () => {
      this.state[key] = Number(range.value)
      this.onChange()
    })
    this.syncers.push(() => {
      const n = this.state[key]
      range.value = String(n)
      value.textContent = n > 0 ? format(t('months'), { n }) : t('anyLength')
      range.setAttribute('aria-valuetext', value.textContent)
    })
    row.append(el('span', 'filter-slider__name', label), range, value)
    return row
  }

  private tasteLine(): HTMLElement {
    const row = this.chipRow(
      ...TASTE_SCALES.flatMap(([key, low, high]) => [
        this.chip(
          t(key),
          () => this.state.taste[key] !== undefined,
          () => {
            if (this.state.taste[key] === undefined) {
              this.state.taste[key] = TASTE_DEFAULT
            } else {
              delete this.state.taste[key]
            }
          },
          // The slider can reach any value, so any target that matches will do.
          () =>
            [1, 2, 3, 4, 5].some((target) =>
              this.wouldShow(() => {
                this.state.taste[key] = target
              }),
            ),
        ),
        this.sub(
          '',
          () => this.state.taste[key] !== undefined,
          this.tasteSlider(key, low, high),
        ),
      ]),
    )
    const hint = el('p', 'filter-hint', t('tasteHint'))
    this.syncers.push(() => {
      hint.hidden = Object.keys(this.state.taste).length === 0
    })
    return this.line(t('taste'), row, hint)
  }

  private tasteSlider(key: TasteKey, low: string, high: string): HTMLElement {
    const row = el('label', 'filter-slider')
    const range = el('input')
    range.type = 'range'
    range.min = '1'
    range.max = '5'
    range.step = '1'
    range.setAttribute('aria-label', format(t('target'), { name: t(key) }))
    range.addEventListener('input', () => {
      this.state.taste[key] = Number(range.value)
      this.onChange()
    })
    this.syncers.push(() => {
      range.value = String(this.state.taste[key] ?? TASTE_DEFAULT)
      range.setAttribute(
        'aria-valuetext',
        format(t('tasteValue'), { value: range.value }),
      )
    })
    row.append(
      el('span', 'filter-slider__end', t(low)),
      range,
      el('span', 'filter-slider__end', t(high)),
    )
    return row
  }
}
