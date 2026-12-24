import { beforeEach, describe, expect, it, vi } from 'vitest'
import { usePictureDepth } from '../../../composables/places/usePictureDepth'

const hasPicture = vi.hoisted(() => vi.fn())
vi.mock('../../../services/places/placesService', () => ({ PlacesService: { hasPicture } }))
const SHEFFIELD = { lat: 53.381, lon: -1.47 }

describe('usePictureDepth', () => {
  beforeEach(() => { hasPicture.mockReset() })

  it('asks for the square in the middle, and says when there is no picture that close', async () => {
    hasPicture.mockResolvedValue(false)
    const d = usePictureDepth()
    await d.look({ at: SHEFFIELD, zoom: 14.2 })
    expect(hasPicture).toHaveBeenCalledWith({ z: 14, x: 8125, y: 5308 })
    expect(d.coarse.value).toBe(true)
    await d.look({ at: SHEFFIELD, zoom: 18.5 })
    expect(hasPicture.mock.lastCall![0].z).toBe(17)
  })

  it('asks nothing where the whole world has pictures, or in another view', async () => {
    hasPicture.mockResolvedValue(false)
    const d = usePictureDepth()
    await d.look({ at: SHEFFIELD, zoom: 14 })
    await d.look({ at: SHEFFIELD, zoom: 13.4 })
    expect(d.coarse.value).toBe(false)
    await d.look({ at: SHEFFIELD, zoom: 14 })
    await d.look(null)
    expect(d.coarse.value).toBe(false)
    expect(hasPicture).toHaveBeenCalledTimes(2)
  })

  it('takes a failure for no answer, and drops an answer about a spot that was left', async () => {
    const d = usePictureDepth()
    hasPicture.mockRejectedValueOnce(new Error('offline'))
    await d.look({ at: SHEFFIELD, zoom: 15 })
    expect(d.coarse.value).toBe(false)
    let late!: (there: boolean) => void
    hasPicture.mockReturnValueOnce(new Promise((done) => { late = done })).mockResolvedValueOnce(true)
    const first = d.look({ at: SHEFFIELD, zoom: 15 })
    await d.look({ at: { lat: 47.377, lon: 8.541 }, zoom: 15 })
    late(false)
    await first
    expect(d.coarse.value).toBe(false)
  })
})
