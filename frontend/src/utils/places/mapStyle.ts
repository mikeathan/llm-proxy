import type { StyleSpecification } from 'maplibre-gl'
import type { GeoPoint, MapLayer, MapLook, MapPalette } from '../../types/places'
import { ringAround } from './geo'

type Rgb = [number, number, number]

const TILES = 'streets'
const PHOTO = 'photo'
const HILLS = 'hills'
/** The ground in 3D has a source of its own, as MapLibre asks: one for the shading and one for the shape. */
const GROUND = 'ground'
/** The deepest zoom each layer has; the service refuses a deeper one. */
export const DEEPEST: Readonly<Record<MapLayer, number>> = { streets: 14, terrain: 12, satellite: 17 }
const PICTURE_SIZE = 512
const HILL_HEIGHT = 1.3
/** The default light turns the walls of far streets into black specks. */
const SOFT_LIGHT = { anchor: 'viewport', color: 'white', intensity: 0.25 }
const REACH = 'reach'
const WAY = 'way'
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
const brightness = (c: Rgb): number => 0.299 * c[0] + 0.587 * c[1] + 0.114 * c[2]

const WHITE: Rgb = [255, 255, 255]

/** The map in the colours of the theme that is on: every one is a token, or two tokens mixed. */
export function paletteFrom(style: CSSStyleDeclaration): MapPalette {
  const land = channels(style, '--surface-raised')
  const canvas = channels(style, '--canvas')
  const ink = channels(style, '--text-primary')
  const paper = brightness(ink) < brightness(canvas)
  const [dark, light] = paper ? [ink, canvas] : [canvas, ink]
  // Streets stay quiet, so that the places are what stands out: lighter than the ground in every theme, white on a light one.
  const road = (share: number) => css(paper ? mix(land, WHITE, 0.6 + share) : mix(land, ink, share))
  return {
    land: css(land),
    green: css(mix(land, channels(style, '--state-success'), 0.16)),
    water: css(mix(land, channels(style, '--accent-info'), 0.2)),
    building: css(mix(land, ink, 0.05)),
    road: road(0.11),
    roadMajor: road(0.2),
    rail: css(mix(land, ink, 0.26)),
    line: css(mix(land, ink, 0.4)),
    text: css(channels(style, '--text-muted')),
    textStrong: css(channels(style, '--text-secondary')),
    halo: css(land),
    shade: css(canvas),
    ring: css(channels(style, '--accent-brand')),
    transit: css(mix(channels(style, '--accent-info'), ink, 0.15)),
    hillShadow: css(mix(land, dark, 0.7)),
    hillLight: css(mix(land, light, 0.8)),
    photoText: css(light),
    photoHalo: css(dark),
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

/** Where a layer's tiles are; the map reads them from this service only. */
type TileAddress = (layer: MapLayer) => string

type Layer = Record<string, unknown>
type Line = [number, number][]

const from = (layer: string) => ({ source: TILES, 'source-layer': layer })
const classIn = (classes: string[]) => ['in', ['get', 'class'], ['literal', classes]]
const ROUND = { 'line-cap': 'round', 'line-join': 'round' }

function sourcesOf(look: MapLook, tiles: TileAddress, centre: GeoPoint | null, meters: number, way: Line) {
  const ground = { type: 'raster-dem', tiles: [tiles('terrain')], maxzoom: DEEPEST.terrain, tileSize: PICTURE_SIZE, encoding: 'terrarium' }
  return {
    [TILES]: { type: 'vector', tiles: [tiles('streets')], maxzoom: DEEPEST.streets },
    [REACH]: { type: 'geojson', data: reach(centre, meters) },
    ...(way.length ? { [WAY]: { type: 'geojson', data: { type: 'Feature', properties: {}, geometry: { type: 'LineString', coordinates: way } } } } : {}),
    ...(look.view === 'satellite' ? { [PHOTO]: { type: 'raster', tiles: [tiles('satellite')], maxzoom: DEEPEST.satellite, tileSize: PICTURE_SIZE } } : {}),
    ...(look.view === 'terrain' ? { [HILLS]: ground } : {}),
    ...(look.threeD ? { [GROUND]: ground } : {}),
  }
}

/** The drawn ground, water and streets, which a picture from above takes the place of. */
function groundLayers(p: MapPalette, look: MapLook): Layer[] {
  const hills = look.view === 'terrain'
    ? [{ id: 'hills', type: 'hillshade', source: HILLS, paint: { 'hillshade-shadow-color': p.hillShadow, 'hillshade-highlight-color': p.hillLight, 'hillshade-accent-color': p.hillShadow, 'hillshade-exaggeration': 0.6 } }]
    : []
  return [
    { id: 'land', type: 'background', paint: { 'background-color': p.land } },
    { id: 'landcover', type: 'fill', ...from('landcover'), filter: classIn(['wood', 'grass', 'wetland']), paint: { 'fill-color': p.green, 'fill-opacity': 0.7 } },
    { id: 'park', type: 'fill', ...from('park'), paint: { 'fill-color': p.green } },
    { id: 'landuse', type: 'fill', ...from('landuse'), filter: classIn(['cemetery', 'pitch', 'park', 'playground', 'zoo']), paint: { 'fill-color': p.green } },
    ...hills,
    { id: 'water', type: 'fill', ...from('water'), paint: { 'fill-color': p.water } },
    { id: 'waterway', type: 'line', ...from('waterway'), paint: { 'line-color': p.water, 'line-width': byZoom(8, 0.5, 16, 4) } },
    { id: 'building', type: 'fill', ...from('building'), minzoom: 13, paint: { 'fill-color': p.building } },
    { id: 'path', type: 'line', ...from('transportation'), minzoom: 13, filter: classIn(['path', 'track']), paint: { 'line-color': p.road, 'line-width': 1, 'line-dasharray': [2, 2] } },
    { id: 'rail', type: 'line', ...from('transportation'), minzoom: 10, filter: classIn(['rail', 'transit']), paint: { 'line-color': p.rail, 'line-width': 1 } },
    { id: 'street', type: 'line', ...from('transportation'), minzoom: 9, filter: classIn(STREETS), layout: ROUND, paint: { 'line-color': p.road, 'line-width': byZoom(10, 0.4, 14, 2, 18, 14) } },
    { id: 'major', type: 'line', ...from('transportation'), filter: classIn(MAJOR), layout: ROUND, paint: { 'line-color': p.roadMajor, 'line-width': byZoom(5, 0.5, 14, 3.5, 18, 18) } },
  ]
}

/** A picture from above, with the main roads drawn thinly over it so the names have something to stand on. */
const photoLayers = (p: MapPalette): Layer[] => [
  { id: 'land', type: 'background', paint: { 'background-color': p.photoHalo } },
  { id: 'photo', type: 'raster', source: PHOTO },
  { id: 'major', type: 'line', ...from('transportation'), filter: classIn(MAJOR), layout: ROUND, paint: { 'line-color': p.photoText, 'line-opacity': 0.45, 'line-width': byZoom(5, 0.4, 14, 1.5, 18, 5) } },
]

/** Solid buildings hide the streets behind them, so they are seen through while a route is drawn. */
const SOLID = 0.9
const SEEN_THROUGH = 0.35

const buildingsUp = (p: MapPalette, opacity: number): Layer => ({
  id: 'building-3d', type: 'fill-extrusion', ...from('building'), minzoom: 14, filter: ['!=', ['get', 'hide_3d'], true],
  paint: { 'fill-extrusion-color': p.building, 'fill-extrusion-opacity': opacity, 'fill-extrusion-height': ['coalesce', ['get', 'render_height'], 5], 'fill-extrusion-base': ['coalesce', ['get', 'render_min_height'], 0] },
})

/** Names, each as text in the browser's own font. */
function nameLayers(p: MapPalette, look: MapLook): Layer[] {
  const onPhoto = look.view === 'satellite'
  const paint = (color: string) => ({ 'text-color': onPhoto ? p.photoText : color, 'text-halo-color': onPhoto ? p.photoHalo : p.halo, 'text-halo-width': 1.4 })
  const text = (field: unknown, size: number, more: object = {}) => ({ 'text-field': field, 'text-font': FONT, 'text-size': size, ...more })
  const peaks: Layer[] = look.view === 'terrain'
    ? [{ id: 'peak', type: 'symbol', ...from('mountain_peak'), minzoom: 9, filter: ['all', ['has', 'ele'], ['has', 'name']], layout: text(['concat', NAME, ' ', ['to-string', ['get', 'ele']], ' m'], 11, { 'text-max-width': 7 }), paint: paint(p.textStrong) }]
    : []
  const numbers: Layer[] = look.view === 'city'
    ? [{ id: 'house-number', type: 'symbol', ...from('housenumber'), minzoom: 17, layout: text(['get', 'housenumber'], 10), paint: paint(p.text) }]
    : []
  return [
    ...numbers,
    { id: 'street-name', type: 'symbol', ...from('transportation_name'), minzoom: 14, layout: text(NAME, 11, { 'symbol-placement': 'line' }), paint: paint(p.text) },
    { id: 'water-name', type: 'symbol', ...from('water_name'), layout: text(NAME, 11, { 'text-max-width': 6 }), paint: paint(p.text) },
    ...peaks,
    { id: 'quarter', type: 'symbol', ...from('place'), minzoom: 11, maxzoom: 16, filter: classIn(['suburb', 'quarter', 'neighbourhood', 'hamlet', 'village']), layout: text(NAME, 12, { 'text-max-width': 7 }), paint: paint(p.textStrong) },
    { id: 'town', type: 'symbol', ...from('place'), minzoom: 5, maxzoom: 14, filter: classIn(['city', 'town']), layout: text(NAME, 14, { 'text-max-width': 8 }), paint: paint(p.textStrong) },
    { id: 'country', type: 'symbol', ...from('place'), maxzoom: 7, filter: classIn(['country']), layout: text(NAME, 12, { 'text-max-width': 7 }), paint: paint(p.textStrong) },
  ]
}

/** Rail lines, stations and stops in a colour of their own, over the streets. */
function transitLayers(p: MapPalette): Layer[] {
  const stop = (id: string, classes: string[], minzoom: number, radius: number) => ({
    id, type: 'circle', ...from('poi'), minzoom, filter: classIn(classes), paint: { 'circle-radius': radius, 'circle-color': p.halo, 'circle-stroke-color': p.transit, 'circle-stroke-width': 2 },
  })
  return [
    { id: 'transit-line', type: 'line', ...from('transportation'), minzoom: 8, filter: classIn(['rail', 'transit']), layout: ROUND, paint: { 'line-color': p.transit, 'line-width': byZoom(8, 0.8, 14, 2.5, 18, 5) } },
    stop('bus-stop', ['bus'], 15, 3),
    stop('station', ['railway'], 11, 4.5),
    { id: 'station-name', type: 'symbol', ...from('poi'), minzoom: 12, filter: classIn(['railway']), layout: { 'text-field': NAME, 'text-font': FONT, 'text-size': 12, 'text-offset': [0, 1.1], 'text-anchor': 'top', 'text-max-width': 8 }, paint: { 'text-color': p.transit, 'text-halo-color': p.halo, 'text-halo-width': 1.6 } },
  ]
}

/** The way of a route: a line in the theme's own colour, with an edge that parts it from the streets or the picture under it. */
const wayLayers = (p: MapPalette, photo: boolean): Layer[] => [
  { id: 'way-edge', type: 'line', source: WAY, layout: ROUND, paint: { 'line-color': photo ? p.photoHalo : p.halo, 'line-width': byZoom(8, 6, 16, 11) } },
  { id: 'way', type: 'line', source: WAY, layout: ROUND, paint: { 'line-color': p.ring, 'line-width': byZoom(8, 3, 16, 6) } },
]

/** The whole style of one view of the map: its ground, the circle that was searched, a route if there is one, and the names. Points of interest are left to our own markers. */
export function placesStyle(p: MapPalette, tiles: TileAddress, look: MapLook, centre: GeoPoint | null, meters: number, way: Line = []): StyleSpecification {
  const photo = look.view === 'satellite'
  return {
    version: 8,
    projection: { type: look.threeD ? 'globe' : 'mercator' },
    ...(look.threeD ? { terrain: { source: GROUND, exaggeration: HILL_HEIGHT }, sky: { 'sky-color': p.water, 'horizon-color': p.land, 'fog-color': p.land }, light: SOFT_LIGHT } : {}),
    sources: sourcesOf(look, tiles, centre, meters, way),
    layers: [
      ...(photo ? photoLayers(p) : groundLayers(p, look)),
      { id: 'border', type: 'line', ...from('boundary'), filter: ['<=', ['get', 'admin_level'], 4], paint: { 'line-color': photo ? p.photoText : p.line, 'line-width': 0.8, 'line-dasharray': [4, 3] } },
      ...(look.view === 'transit' ? transitLayers(p) : []),
      { id: 'outside', type: 'fill', source: REACH, filter: ['==', ['get', 'part'], 'outside'], paint: { 'fill-color': p.shade, 'fill-opacity': 0.35 } },
      { id: 'edge', type: 'line', source: REACH, filter: ['==', ['get', 'part'], 'edge'], paint: { 'line-color': p.ring, 'line-width': 1.2, 'line-opacity': 0.6 } },
      ...(way.length ? wayLayers(p, photo) : []),
      ...(look.threeD && !photo ? [buildingsUp(p, way.length ? SEEN_THROUGH : SOLID)] : []),
      ...nameLayers(p, look),
    ],
  } as unknown as StyleSpecification
}
