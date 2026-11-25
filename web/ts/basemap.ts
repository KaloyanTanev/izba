// The MapLibre maps of the app. Every request to the style's origin goes
// through the app's /tiles proxy instead, so blocker extensions that match
// the tile host can't strip the borders, names and street tiles.
import {
  Map as MapLibre,
  type MapOptions,
  NavigationControl,
} from 'maplibre-gl'

// Without a style URL the map is blank, but the pins still show.
const BLANK: MapOptions['style'] = { version: 8, sources: {}, layers: [] }

/** Rewrites a URL on `origin` to the same path under this page's /tiles. */
export function viaProxy(url: string, origin: string): string {
  return url.startsWith(`${origin}/`)
    ? `${location.origin}/tiles${url.slice(origin.length)}`
    : url
}

/**
 * A map in `el` drawing `style`, with zoom buttons and north always up (no
 * rotation or tilt). Without WebGL `el` gets a short note instead and the
 * result is null.
 */
export function createMap(
  el: HTMLElement,
  style: string | undefined,
  opts: Pick<MapOptions, 'center' | 'zoom' | 'maxZoom'>,
): MapLibre | null {
  let origin = ''
  try {
    origin = style ? new URL(style).origin : ''
  } catch {
    console.warn('bad map style URL', style)
  }
  let map: MapLibre
  try {
    map = new MapLibre({
      ...opts,
      container: el,
      style: style && origin ? viaProxy(style, origin) : BLANK,
      transformRequest: (url) => ({
        url: origin ? viaProxy(url, origin) : url,
      }),
      dragRotate: false,
      pitchWithRotate: false,
      touchPitch: false,
    })
  } catch (err) {
    console.warn('map not shown', err)
    const note = document.createElement('p')
    note.className = 'map-note'
    note.textContent = 'The map needs WebGL, which this browser has turned off.'
    el.replaceChildren(note)
    return null
  }
  map.touchZoomRotate.disableRotation()
  map.keyboard.disableRotation()
  map.addControl(new NavigationControl({ showCompass: false }), 'top-left')
  return map
}
