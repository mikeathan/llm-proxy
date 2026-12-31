import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { answerPictures, offerPicture, pictureNow } from '../../../lab/stage/picture'
import type { LabPictureHost } from '../../../types/lab/frame'

const canvasOf = (width: number, height: number) => {
  const canvas = document.createElement('canvas')
  canvas.width = width
  canvas.height = height
  Object.defineProperties(canvas, { clientWidth: { value: width }, clientHeight: { value: height } })
  document.body.append(canvas)
  return canvas
}

describe('the picture of an experiment', () => {
  const drawImage = vi.fn()
  let sizes: string[]
  beforeEach(() => {
    sizes = []
    delete (globalThis as LabPictureHost).labPictures
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ fillRect: vi.fn(), drawImage } as never)
    vi.spyOn(HTMLCanvasElement.prototype, 'toDataURL').mockImplementation(function (this: HTMLCanvasElement, type) {
      sizes.push(`${this.width}x${this.height}`)
      return `data:${type};base64,AAAA`
    })
  })
  afterEach(() => { document.body.innerHTML = ''; vi.restoreAllMocks(); drawImage.mockReset() })

  it('is of the largest canvas, drawn in the same go, and no wider than asked for', () => {
    const order: string[] = []
    offerPicture(canvasOf(100, 80), () => { order.push('small'); return true })
    const large = canvasOf(800, 400)
    offerPicture(large, () => { order.push('draw'); return true })
    drawImage.mockImplementation((from) => { order.push(from === large ? 'read' : 'wrong') })
    expect(pictureNow(200)).toBe('data:image/png;base64,AAAA')
    expect(order).toEqual(['draw', 'read'])
    pictureNow(0)
    expect(sizes).toEqual(['200x100', '800x400'])
  })
  it('is of a canvas of the page itself where no stage is larger', () => {
    const own = canvasOf(300, 200)
    pictureNow(0)
    expect(drawImage.mock.calls[0]![0]).toBe(own)
  })
  it('is empty where there is none, nothing is drawn yet or it cannot be read', () => {
    expect(pictureNow(0)).toBe('')
    canvasOf(8, 8)
    expect(pictureNow(0)).toBe('')
    offerPicture(canvasOf(300, 200), () => false)
    expect(pictureNow(0)).toBe('')
    document.body.innerHTML = ''
    canvasOf(300, 200)
    drawImage.mockImplementation(() => { throw new Error('tainted') })
    expect(pictureNow(0)).toBe('')
  })
  it('goes out only as the answer to a question of the page round the frame', () => {
    const post = vi.spyOn(window.parent, 'postMessage').mockImplementation(() => {})
    answerPictures()
    const ask = (data: unknown, source: unknown) => window.dispatchEvent(new MessageEvent('message', { data, source: source as Window }))
    ask({ type: 'lab-picture', ask: 7, width: 100 }, null)
    ask({ type: 'lab-picture', ask: 'x' }, window.parent)
    expect(post).not.toHaveBeenCalled()
    ask({ type: 'lab-picture', ask: 7, width: 100 }, window.parent)
    expect(post).toHaveBeenCalledExactlyOnceWith({ type: 'lab-picture', ask: 7, url: '' }, '*')
  })
})
