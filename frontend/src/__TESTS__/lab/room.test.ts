import { describe, expect, it } from 'vitest'
import { pictureHeight } from '../../lab/room'

describe('the room of a picture', () => {
  it('is its own height in the page, and all that the rest leaves on the full screen', () => {
    expect(pictureHeight(560, null, 100)).toBe(560)
    expect(pictureHeight(560, 800, 100)).toBe(700)
    expect(pictureHeight(560, 800, 0)).toBe(800)
  })
  it('is the whole screen when much stands under it, which is scrolled to', () => {
    expect(pictureHeight(560, 800, 700)).toBe(800)
  })
})
