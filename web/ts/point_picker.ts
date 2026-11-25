// Click or drag a marker on a map; the point is written as "lon,lat" into the
// hidden #location input. An empty value means no point.
import { type LngLat, type LngLatLike, Marker } from 'maplibre-gl'
import { createMap } from './basemap'

const DEFAULT_CENTER: [number, number] = [12, 48]

function parse(value: string): [number, number] | null {
  const [lon, lat] = value.split(',').map(Number)
  if (Number.isFinite(lon) && Number.isFinite(lat) && value.includes(',')) {
    return [lon, lat]
  }
  return null
}

export function initPointPicker(): void {
  const el = document.getElementById('point-picker')
  const input = document.getElementById('location') as HTMLInputElement | null
  if (!el || !input || el.dataset.ready) {
    return
  }
  el.dataset.ready = '1'
  const clear = document.getElementById('point-picker-clear')
  const start = parse(input.value)
  // The map sits in a closed <details>; MapLibre sizes it when it opens.
  const map = createMap(el, el.dataset.style, {
    center: start ?? DEFAULT_CENTER,
    zoom: start ? 8 : 3,
  })
  if (!map) {
    return
  }

  let marker: Marker | null = null
  const write = (ll: LngLat | null) => {
    input.value = ll ? `${ll.lng.toFixed(6)},${ll.lat.toFixed(6)}` : ''
  }
  const place = (ll: LngLatLike) => {
    if (!marker) {
      // MapLibre's own marker is an inline SVG; it takes the app's burgundy.
      const color = getComputedStyle(el).getPropertyValue('--burgundy').trim()
      marker = new Marker({ color, draggable: true }).setLngLat(ll).addTo(map)
      marker.on('dragend', () => write(marker?.getLngLat() ?? null))
    }
    marker.setLngLat(ll)
    write(marker.getLngLat())
  }
  if (start) {
    place(start)
  }
  map.on('click', (e) => place(e.lngLat))
  clear?.addEventListener('click', () => {
    marker?.remove()
    marker = null
    write(null)
  })
}
