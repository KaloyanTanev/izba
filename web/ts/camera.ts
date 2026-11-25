// The label camera on /wines/new: a live square viewfinder takes the front
// label, then the back, and posts both to /wines/scan, which starts the scan.
// The square is the centre of the camera picture, and that square is what is
// sent. A page may only open the camera on a secure (https or localhost)
// address; elsewhere, or when access is refused, it says so and the links to
// pick photos or type it in remain.

type Step = 'front' | 'back'

const STEPS: Record<Step, { kicker: string; title: string; hint: string }> = {
  front: {
    kicker: '1 of 2',
    title: 'Front label',
    hint: 'fit the label inside the frame',
  },
  back: {
    kicker: '2 of 2',
    title: 'Now turn the bottle',
    hint: 'back label, small print and all',
  },
}

const byId = <T extends HTMLElement>(id: string) =>
  document.getElementById(id) as T

class Camera {
  private readonly video = byId<HTMLVideoElement>('camera-video')
  private readonly shutter = byId<HTMLButtonElement>('camera-shutter')
  private readonly off = byId('camera-off')
  private stream: MediaStream | null = null
  private step: Step = 'front'
  private front: Blob | null = null

  constructor() {
    this.shutter.addEventListener('click', () => void this.take())
    byId('camera-retake').addEventListener('click', () => {
      this.front = null
      this.show('front')
    })
    byId('camera-skip').addEventListener('click', () => void this.send(null))
    // Leaving the page (or the app) frees the camera; coming back restarts it.
    window.addEventListener('pagehide', () => this.stop())
    window.addEventListener('pageshow', (e) => {
      if (e.persisted) void this.start()
    })
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible' && !this.live()) {
        void this.start()
      }
    })
    this.show('front')
  }

  async start() {
    if (!window.isSecureContext || !navigator.mediaDevices?.getUserMedia) {
      this.fail(
        'The camera only opens on a secure (https) address. Pick photos instead.',
      )
      return
    }
    try {
      this.stream = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: {
          facingMode: { ideal: 'environment' },
          width: { ideal: 3840 },
          height: { ideal: 2160 },
        },
      })
    } catch (e) {
      const denied = e instanceof DOMException && e.name === 'NotAllowedError'
      this.fail(
        denied
          ? 'Camera access is blocked. Allow it in the browser’s site settings, or pick photos instead.'
          : 'The camera could not start. Pick photos instead.',
      )
      return
    }
    this.off.classList.add('hidden')
    this.video.srcObject = this.stream
    await this.video.play().catch(() => undefined)
    this.shutter.disabled = false
  }

  private live(): boolean {
    return (
      this.stream?.getVideoTracks().some((t) => t.readyState === 'live') ??
      false
    )
  }

  private stop() {
    for (const track of this.stream?.getTracks() ?? []) track.stop()
    this.stream = null
    this.shutter.disabled = true
  }

  private fail(message: string) {
    this.stop()
    this.off.textContent = message
    this.off.classList.remove('hidden')
  }

  private show(step: Step) {
    this.step = step
    const text = STEPS[step]
    byId('camera-kicker').textContent = text.kicker
    byId('camera-title').textContent = text.title
    byId('camera-hint').textContent = text.hint
    this.shutter.setAttribute(
      'aria-label',
      step === 'front' ? 'Take the front photo' : 'Take the back photo',
    )
    byId('camera-links-front').classList.toggle('hidden', step !== 'front')
    byId('camera-links-back').classList.toggle('hidden', step !== 'back')
  }

  private async take() {
    if (!this.live() || this.video.videoWidth === 0) {
      return
    }
    const photo = await grab(this.video)
    const view = this.video.parentElement
    view?.classList.remove('camera__view--flash')
    void view?.offsetWidth // restart the flash animation
    view?.classList.add('camera__view--flash')
    if (this.step === 'front') {
      this.front = photo
      this.show('back')
    } else {
      await this.send(photo)
    }
  }

  // Posts the photos like the upload form does and follows the scan's
  // redirect; an error page's message is shown in the viewfinder.
  private async send(back: Blob | null) {
    if (!this.front) {
      return
    }
    this.shutter.disabled = true
    byId('camera-busy').classList.remove('hidden')
    const form = new FormData()
    form.set('front', this.front, 'front.jpg')
    if (back) form.set('back', back, 'back.jpg')
    form.set('use_photos', 'on')
    try {
      const res = await fetch('/wines/scan', { method: 'POST', body: form })
      if (res.ok && res.redirected) {
        this.stop()
        window.location.assign(res.url)
        return
      }
      const page = new DOMParser().parseFromString(
        await res.text(),
        'text/html',
      )
      throw new Error(
        page.querySelector('.error-box')?.textContent?.trim() ||
          'The scan could not start.',
      )
    } catch (e) {
      byId('camera-busy').classList.add('hidden')
      this.shutter.disabled = false
      this.off.textContent = `${(e as Error).message} Try again.`
      this.off.classList.remove('hidden')
      window.setTimeout(() => this.off.classList.add('hidden'), 4000)
    }
  }
}

// The centre square of the current frame, as a JPEG.
function grab(video: HTMLVideoElement): Promise<Blob> {
  const w = video.videoWidth
  const h = video.videoHeight
  const side = Math.min(w, h)
  const canvas = document.createElement('canvas')
  canvas.width = side
  canvas.height = side
  canvas
    .getContext('2d')
    ?.drawImage(
      video,
      (w - side) / 2,
      (h - side) / 2,
      side,
      side,
      0,
      0,
      side,
      side,
    )
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      (b) => (b ? resolve(b) : reject(new Error('No photo.'))),
      'image/jpeg',
      0.92,
    ),
  )
}

void new Camera().start()
