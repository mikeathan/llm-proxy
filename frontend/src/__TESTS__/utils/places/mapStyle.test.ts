import { describe, expect, it } from 'vitest'
import { paletteFrom, placesStyle } from '../../../utils/places/mapStyle'

const tokens = (over: Record<string, string> = {}) => ({ getPropertyValue: (t: string) => over[t] ?? '10 20 30' }) as unknown as CSSStyleDeclaration
const style = (centre: { lat: number; lon: number } | null) => placesStyle(paletteFrom(tokens()), 'http://here/tiles/{z}/{x}/{y}', 14, centre, 1500)

describe('the map style', () => {
  it('takes its colours from the theme, and still draws where a token is missing', () => {
    expect(paletteFrom(tokens({ '--accent-brand': '170 40 10' })).ring).toBe('rgb(170,40,10)')
    expect(paletteFrom(tokens({ '--accent-brand': '' })).ring).toBe('rgb(128,128,128)')
    expect(paletteFrom(tokens({ '--surface-raised': '0 0 0' })).land).not.toBe(paletteFrom(tokens({ '--surface-raised': '255 255 255' })).land)
  })

  it('asks no server but this one: no fonts, no icons, one tile address', () => {
    const s = style({ lat: 1, lon: 2 })
    expect(s.glyphs).toBeUndefined()
    expect(s.sprite).toBeUndefined()
    expect(JSON.stringify(s).match(/https?:\/\/[^/"]+/g)).toEqual(['http://here'])
  })

  it('shades what was not searched, and nothing before there is a centre', () => {
    const data = (c: { lat: number; lon: number } | null) => (style(c).sources.reach as unknown as { data: { features: { properties: { part: string } }[] } }).data.features
    expect(data({ lat: 1, lon: 2 }).map((f) => f.properties.part)).toEqual(['outside', 'edge'])
    expect(data(null)).toEqual([])
  })
})
