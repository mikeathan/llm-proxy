import asphalt from './asphalt.jpg?inline'
import earth from './earth.jpg?inline'
import grass from './grass.jpg?inline'
import gravel from './gravel.jpg?inline'
import plaster from './plaster.jpg?inline'
import stone from './stone.jpg?inline'
import wood from './wood.jpg?inline'
import { grainOf } from '../grain'
import type { LabPhoto } from '../../../types/lab'

// The frame can load nothing, so the pictures are in the library itself, and are only decoded here.

export const PHOTO_SIDE = 256
/** How much each varies what it is laid on. */
const PHOTOS: Record<LabPhoto, { data: string; much: number }> = {
  stone: { data: stone, much: 0.14 }, wood: { data: wood, much: 0.11 }, asphalt: { data: asphalt, much: 0.13 }, earth: { data: earth, much: 0.11 },
  plaster: { data: plaster, much: 0.07 }, grass: { data: grass, much: 0.24 }, gravel: { data: gravel, much: 0.2 },
}

export function readPhoto(name: LabPhoto, done: (grain: Float32Array) => void): void {
  if (typeof Image === 'undefined') return
  const { data, much } = PHOTOS[name]
  const picture = new Image()
  picture.onload = () => {
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = PHOTO_SIDE
    const pen = canvas.getContext('2d', { willReadFrequently: true })
    if (!pen) return
    pen.drawImage(picture, 0, 0, PHOTO_SIDE, PHOTO_SIDE)
    done(grainOf(pen.getImageData(0, 0, PHOTO_SIDE, PHOTO_SIDE).data, PHOTO_SIDE, much))
  }
  picture.src = data
}
