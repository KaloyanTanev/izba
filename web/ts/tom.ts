// Turns <select data-tom="..."> into TomSelect widgets.
//   multi-create   many values, new ones can be typed (grapes, attributes, ...)
//   single-create  one value, new ones can be typed (region, appellation, size)
// Created items post their plain text; the server creates them by name.
import TomSelect from 'tom-select'

export function initTom(root: ParentNode = document): void {
  for (const el of root.querySelectorAll<HTMLSelectElement>(
    'select[data-tom]',
  )) {
    const mode = el.dataset.tom ?? ''
    const multi = mode.startsWith('multi')
    new TomSelect(el, {
      create: mode.endsWith('create'),
      createOnBlur: true,
      maxItems: multi ? null : 1,
      closeAfterSelect: !multi,
      plugins: multi ? ['remove_button'] : [],
    })
  }
}
