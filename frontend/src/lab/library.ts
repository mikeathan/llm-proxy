import * as three from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import { photosOf } from './looks/grain'
import { PHOTO_SIDE, readPhoto } from './looks/photos/read'
import { stage3d } from './stage/stage'

// What the page hands the closed frame before an experiment's own script when it draws in 3D (ADR-0188): three.js as the global THREE, and a stage (stage.ts).
// It is built into one text (vite/frameLibrary.ts) and runs in the frame, never in this page. The builder is told these names (backend
// core/widgetsource/experiment.go); a test holds the two together.

// three.js reads only the comma form of rgb(), and turns the space form, which the page's colours have, into white with no more than a warning. The browser
// itself turns any colour it knows into one three.js knows.
const UNREAD = '#000001'
let pen: CanvasRenderingContext2D | null = null
function plainColour(style: string): string {
  pen ??= document.createElement('canvas').getContext('2d')
  if (!pen) return style
  pen.fillStyle = UNREAD
  pen.fillStyle = style
  return pen.fillStyle === UNREAD ? style : pen.fillStyle
}
const setStyle = three.Color.prototype.setStyle
three.Color.prototype.setStyle = function (this: three.Color, style: string, space?: string) {
  return setStyle.call(this, plainColour(style), space)
}

// Models write OrbitControls both ways.
// The photographs are here once, for the ready surfaces and the city alike.
Object.assign(globalThis, { THREE: { ...three, OrbitControls }, OrbitControls, stage3d, labPhotos: photosOf(PHOTO_SIDE, readPhoto) })
