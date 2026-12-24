import type { StyleSpecification } from 'maplibre-gl'
import type { GeoPoint, MapPalette } from '../../types/places'
import { ringAround } from './geo'

type Rgb = [number, number, number]

const TILES = 'streets'
const REACH = 'reach'
/** Names are drawn with the browser's own font: no font file is fetched. */
const FONT = ['sans-serif']
const WHOLE_WORLD: [number, number][] = [[-180, -85], [180, -85], [180, 85], [-180, 85], [-180, -85]]
const NOTHING = { type: 'FeatureCollection' as const, features: [] }
const NAME = ['coalesce', ['get', 'name:latin'], ['get', 'name']]

function channels(css: CSSStyleDeclaration, token: string): Rgb {
  const parts = css.getPropertyValue(token).trim().split(/\s+/).map(Number)
  return parts.length === 3 && parts.every(Number.isFinite) ? (parts as Rgb) : [128, 128, 128]
}

const mix = (a: Rgb, b: Rgb, share: number): Rgb => a.map((v, i) => Math.round(v + (b[i]! - v) * share)) as Rgb
const css = (c: Rgb): string => `rgb(${c.join(',')})`

/** The map in the colours of the theme that is on: every one is a token, or two tokens mixed. */
export function paletteFrom(style: CSSStyleDeclaration): MapPalette {
  const land = channels(style, '--surface-raised')
  const canvas = channels(style, '--canvas')
  const ink = channels(style, '--text-primary')
  return {
    land: css(land),
    green: css(mix(land, channels(style, '--state-success'), 0.16)),
    water: css(mix(land, channels(style, '--accent-info'), 0.3)),
    building: css(mix(land, ink, 0.07)),
    road: css(mix(land, ink, 0.2)),
    roadMajor: css(mix(land, ink, 0.34)),
    rail: css(mix(land, ink, 0.26)),
    line: css(mix(land, ink, 0.4)),
    text: css(channels(style, '--text-muted')),
    textStrong: css(channels(style, '--text-secondary')),
    halo: css(land),
    shade: css(canvas),
    ring: css(channels(style, '--accent-brand')),
  }
}

/** The searched circle, and everything outside it, which the map shades. */
function reach(centre: GeoPoint | null, meters: number) {
  if (!centre) return NOTHING
  const ring = ringAround(centre, meters)
  const shape = (part: string, type: 'Polygon' | 'LineString', coordinates: unknown) => ({ type: 'Feature' as const, properties: { part }, geometry: { type, coordinates } })
  return { type: 'FeatureCollection' as const, features: [shape('outside', 'Polygon', [WHOLE_WORLD, ring]), shape('edge', 'LineString', ring)] }
}

const byZoom = (...stops: number[]) => ['interpolate', ['exponential', 1.5], ['zoom'], ...stops]
const MAJOR = ['motorway', 'trunk', 'primary']
const STREETS = ['secondary', 'tertiary', 'minor', 'service']

/** The whole style: the streets of an OpenMapTiles tile, their names, and the circle that was searched. Points of interest are left to our own markers. */
export function placesStyle(p: MapPalette, tiles: string, maxZoom: number, centre: GeoPoint | null, meters: number): StyleSpecification {
  const from = (layer: string) => ({ source: TILES, 'source-layer': layer })
  const classIn = (classes: string[]) => ['in', ['get', 'class'], ['literal', classes]]
  const label = (color: string) => ({ 'text-color': color, 'text-halo-color': p.halo, 'text-halo-width': 1.4 })
  return {
    version: 8,
    sources: {
      [TILES]: { type: 'vector', tiles: [tiles], maxzoom: maxZoom },
      [REACH]: { type: 'geojson', data: reach(centre, meters) },
    },
    layers: [
      { id: 'land', type: 'background', paint: { 'background-color': p.land } },
      { id: 'landcover', type: 'fill', ...from('landcover'), filter: classIn(['wood', 'grass', 'wetland']), paint: { 'fill-color': p.green, 'fill-opacity': 0.7 } },
      { id: 'park', type: 'fill', ...from('park'), paint: { 'fill-color': p.green } },
      { id: 'landuse', type: 'fill', ...from('landuse'), filter: classIn(['cemetery', 'pitch', 'park', 'playground', 'zoo']), paint: { 'fill-color': p.green } },
      { id: 'water', type: 'fill', ...from('water'), paint: { 'fill-color': p.water } },
      { id: 'waterway', type: 'line', ...from('waterway'), paint: { 'line-color': p.water, 'line-width': byZoom(8, 0.5, 16, 4) } },
      { id: 'building', type: 'fill', ...from('building'), minzoom: 13, paint: { 'fill-color': p.building } },
      { id: 'path', type: 'line', ...from('transportation'), minzoom: 13, filter: classIn(['path', 'track']), paint: { 'line-color': p.road, 'line-width': 1, 'line-dasharray': [2, 2] } },
      { id: 'rail', type: 'line', ...from('transportation'), minzoom: 10, filter: classIn(['rail', 'transit']), paint: { 'line-color': p.rail, 'line-width': 1 } },
      { id: 'street', type: 'line', ...from('transportation'), minzoom: 9, filter: classIn(STREETS), layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': p.road, 'line-width': byZoom(10, 0.4, 14, 2, 18, 14) } },
      { id: 'major', type: 'line', ...from('transportation'), filter: classIn(MAJOR), layout: { 'line-cap': 'round', 'line-join': 'round' }, paint: { 'line-color': p.roadMajor, 'line-width': byZoom(5, 0.5, 14, 3.5, 18, 18) } },
      { id: 'border', type: 'line', ...from('boundary'), filter: ['<=', ['get', 'admin_level'], 4], paint: { 'line-color': p.line, 'line-width': 0.8, 'line-dasharray': [4, 3] } },
      { id: 'outside', type: 'fill', source: REACH, filter: ['==', ['get', 'part'], 'outside'], paint: { 'fill-color': p.shade, 'fill-opacity': 0.55 } },
      { id: 'edge', type: 'line', source: REACH, filter: ['==', ['get', 'part'], 'edge'], paint: { 'line-color': p.ring, 'line-width': 1.5 } },
      { id: 'street-name', type: 'symbol', ...from('transportation_name'), minzoom: 14, layout: { 'text-field': NAME, 'text-font': FONT, 'text-size': 11, 'symbol-placement': 'line' }, paint: label(p.text) },
      { id: 'water-name', type: 'symbol', ...from('water_name'), layout: { 'text-field': NAME, 'text-font': FONT, 'text-size': 11, 'text-max-width': 6 }, paint: label(p.text) },
      { id: 'quarter', type: 'symbol', ...from('place'), minzoom: 11, maxzoom: 16, filter: classIn(['suburb', 'quarter', 'neighbourhood', 'hamlet', 'village']), layout: { 'text-field': NAME, 'text-font': FONT, 'text-size': 12, 'text-max-width': 7 }, paint: label(p.textStrong) },
      { id: 'town', type: 'symbol', ...from('place'), minzoom: 5, maxzoom: 14, filter: classIn(['city', 'town']), layout: { 'text-field': NAME, 'text-font': FONT, 'text-size': 14, 'text-max-width': 8 }, paint: label(p.textStrong) },
      { id: 'country', type: 'symbol', ...from('place'), maxzoom: 7, filter: classIn(['country']), layout: { 'text-field': NAME, 'text-font': FONT, 'text-size': 12, 'text-max-width': 7 }, paint: label(p.textStrong) },
    ],
  } as StyleSpecification
}
