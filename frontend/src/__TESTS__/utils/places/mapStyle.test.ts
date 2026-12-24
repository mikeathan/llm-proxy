import { describe, expect, it } from 'vitest'
import { validateStyleMin } from '@maplibre/maplibre-gl-style-spec'
import { paletteFrom, placesStyle } from '../../../utils/places/mapStyle'
import type { MapLook } from '../../../types/places'

const tokens = (over: Record<string, string> = {}) => ({ getPropertyValue: (t: string) => over[t] ?? '10 20 30' }) as unknown as CSSStyleDeclaration
const style = (centre: { lat: number; lon: number } | null, look: MapLook = { view: 'city', threeD: false }) => placesStyle(paletteFrom(tokens()), (layer) => `http://here/tiles/${layer}/{z}/{x}/{y}`, look, centre, 1500)
const VIEWS = ['city', 'transit', 'terrain', 'satellite'] as const

describe('the map style', () => {
  it('takes its colours from the theme, and still draws where a token is missing', () => {
    expect(paletteFrom(tokens({ '--accent-brand': '170 40 10' })).ring).toBe('rgb(170,40,10)')
    expect(paletteFrom(tokens({ '--accent-brand': '' })).ring).toBe('rgb(128,128,128)')
    expect(paletteFrom(tokens({ '--surface-raised': '0 0 0' })).land).not.toBe(paletteFrom(tokens({ '--surface-raised': '255 255 255' })).land)
  })

  it('asks no server but this one: no fonts, no icons, one tile address', () => {
    for (const view of VIEWS) {
      const s = style({ lat: 1, lon: 2 }, { view, threeD: true })
      expect(s.glyphs).toBeUndefined()
      expect(s.sprite).toBeUndefined()
      expect(new Set(JSON.stringify(s).match(/https?:\/\/[^/"]+/g))).toEqual(new Set(['http://here']))
    }
  })

  it('is a style the map understands, in every view, flat and in 3D', () => {
    for (const view of VIEWS) for (const threeD of [false, true]) expect(validateStyleMin(style({ lat: 1, lon: 2 }, { view, threeD })), `${view} ${threeD}`).toEqual([])
  })

  it('reads the hills and the pictures only in the views that show them', () => {
    const sources = (look: MapLook) => Object.keys(style(null, look).sources).sort()
    expect(sources({ view: 'city', threeD: false })).toEqual(['reach', 'streets'])
    expect(sources({ view: 'transit', threeD: false })).toEqual(['reach', 'streets'])
    expect(sources({ view: 'terrain', threeD: false })).toEqual(['hills', 'reach', 'streets'])
    expect(sources({ view: 'satellite', threeD: true })).toEqual(['ground', 'photo', 'reach', 'streets'])
  })

  it('draws a route over the shaded ground and under the names, in every view, and has no trace of one otherwise', () => {
    for (const view of VIEWS) {
      const s = placesStyle(paletteFrom(tokens()), () => 'http://here/{z}/{x}/{y}', { view, threeD: true }, null, 0, [[1, 2], [3, 4]])
      expect(validateStyleMin(s), view).toEqual([])
      const ids = s.layers.map((l) => l.id)
      expect(ids.indexOf('way-edge')).toBeGreaterThan(ids.indexOf('outside'))
      expect(ids.indexOf('way')).toBe(ids.indexOf('way-edge') + 1)
      expect(ids.indexOf('way')).toBeLessThan(ids.indexOf('street-name'))
      // Buildings must not hide the way that is looked for.
      const buildings = (list: typeof s) => (list.layers.find((l) => l.id === 'building-3d')?.paint as Record<string, number> | undefined)?.['fill-extrusion-opacity']
      if (view !== 'satellite') expect(buildings(s)).toBeLessThan(buildings(style(null, { view, threeD: true }))! / 2)
    }
    expect(JSON.stringify(style({ lat: 1, lon: 2 }))).not.toContain('"way')
  })

  it('writes light names over a picture in a light theme and in a dark one', () => {
    const light = paletteFrom(tokens({ '--text-primary': '10 10 10', '--canvas': '250 250 250' }))
    const dark = paletteFrom(tokens({ '--text-primary': '250 250 250', '--canvas': '10 10 10' }))
    expect([light.photoText, light.photoHalo]).toEqual([dark.photoText, dark.photoHalo])
  })

  it('shades what was not searched, and nothing before there is a centre', () => {
    const data = (c: { lat: number; lon: number } | null) => (style(c).sources.reach as unknown as { data: { features: { properties: { part: string } }[] } }).data.features
    expect(data({ lat: 1, lon: 2 }).map((f) => f.properties.part)).toEqual(['outside', 'edge'])
    expect(data(null)).toEqual([])
  })
})
