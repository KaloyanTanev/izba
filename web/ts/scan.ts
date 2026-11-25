// The scan pages: a preview of each chosen label photo on the upload page, and
// the waiting page's status poll.
for (const input of document.querySelectorAll<HTMLInputElement>(
  'input[type=file][data-preview]',
)) {
  input.addEventListener('change', () => {
    const img = document.getElementById(
      input.dataset.preview as string,
    ) as HTMLImageElement | null
    const file = input.files?.[0]
    if (!img) return
    const tile = input.closest('.scan-tile')
    if (img.src.startsWith('blob:')) URL.revokeObjectURL(img.src)
    if (file?.type.startsWith('image/')) {
      img.src = URL.createObjectURL(file)
      img.classList.remove('hidden')
      tile?.classList.add('scan-tile--filled')
    } else {
      img.removeAttribute('src')
      img.classList.add('hidden')
      tile?.classList.remove('scan-tile--filled')
    }
  })
}

// Polls the waiting page's status element every 2s: the answer replaces it,
// and an X-Redirect header moves on to the result.
function poll(el: HTMLElement): void {
  window.setTimeout(async () => {
    let res: Response
    try {
      res = await fetch(el.dataset.poll as string)
    } catch {
      poll(el) // offline for a moment: keep trying
      return
    }
    const to = res.headers.get('X-Redirect')
    if (to) {
      window.location.assign(to)
      return
    }
    const doc = new DOMParser().parseFromString(await res.text(), 'text/html')
    const next = doc.body.firstElementChild as HTMLElement | null
    if (!next) {
      poll(el)
      return
    }
    el.replaceWith(next)
    if (next.dataset.poll) poll(next)
  }, 2000)
}

const status = document.querySelector<HTMLElement>('[data-poll]')
if (status) poll(status)
