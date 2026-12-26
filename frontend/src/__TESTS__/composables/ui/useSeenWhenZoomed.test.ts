import { describe, expect, it } from 'vitest'
import { placeWhenZoomed } from '../../../composables/ui/useSeenWhenZoomed'

const bar = { left: 0, top: 616, width: 390, height: 44 }
const within = { left: 0, top: 0, width: 390, height: 1000 }
const seen = { left: 100, top: 200, width: 156, height: 264 }

describe('a bar while the page is zoomed in', () => {
  it('stays as it is without a zoom', () => {
    expect(placeWhenZoomed(bar, within, { left: 0, top: 0, width: 390, height: 660 }, 1)).toBeNull()
  })
  it('goes to the foot of the part that is seen, as large as before', () => {
    const to = placeWhenZoomed(bar, within, seen, 2.5)!
    expect(to.scale).toBeCloseTo(0.4)
    expect(bar.left + to.x).toBeCloseTo(100)
    expect(bar.top + to.y + bar.height * to.scale).toBeCloseTo(464)
  })
  it('goes no lower than where it stands by itself, above a menu', () => {
    const to = placeWhenZoomed({ ...bar, top: 560 }, within, { ...seen, top: 396 }, 2.5)!
    expect(560 + to.y + bar.height * to.scale).toBeCloseTo(604)
  })
  it('stays away where nothing of its picture is seen', () => {
    expect(placeWhenZoomed(bar, { ...within, top: 500 }, seen, 2.5)).toBeNull()
    expect(placeWhenZoomed({ ...bar, top: 100 }, within, seen, 2.5)).toBeNull()
  })
})
