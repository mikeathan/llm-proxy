import { Color, PerspectiveCamera, WebGLRenderer } from 'three'
import { CANVAS_SCENE_NO_WEBGL, SCENE_VIEW } from '../../constants/canvas'
import type { CanvasImage, Scene } from '../../types/canvas'
import { effectsOf, makeRig } from './sceneEffects'
import { attachEnvironment, configureRenderer, releaseEnvironment } from './sceneLook'
import { buildWorld, DEG, placeCamera } from './sceneWorld'

// A checked scene (parseScene) drawn once to a picture: the still a card shows until it is live (liveScene), and what Download and
// Pin keep. One renderer, so one WebGL context for the whole page however many scenes there are (a browser allows only a few); it
// draws, the picture is read, and the next scene reuses it.

let renderer: WebGLRenderer | null = null

function sharedRenderer(): WebGLRenderer | null {
  if (renderer) return renderer
  try {
    renderer = new WebGLRenderer({ antialias: true, alpha: true, preserveDrawingBuffer: true })
    configureRenderer(renderer)
    renderer.setSize(SCENE_VIEW.width, SCENE_VIEW.height, false)
    // A lost context (a graphics reset, or a tab left idle) leaves a renderer that draws nothing: forget it, and the next scene makes a new one.
    const made = renderer
    renderer.domElement.addEventListener('webglcontextlost', () => { releaseEnvironment(made); renderer = null })
    return renderer
  } catch {
    return null
  }
}

/** Draws the scene seen from `turn` degrees around its vertical axis. */
export function renderScene(scene: Scene, turn: number): CanvasImage {
  const gl = sharedRenderer()
  if (!gl) return { ok: false, problem: CANVAS_SCENE_NO_WEBGL }
  const { world, dispose } = buildWorld(scene)
  const camera = new PerspectiveCamera(SCENE_VIEW.fov, SCENE_VIEW.width / SCENE_VIEW.height)
  placeCamera(camera, world, scene.camera, turn * DEG)
  if (scene.background) gl.setClearColor(new Color(scene.background), 1)
  else gl.setClearColor(0x000000, 0)
  attachEnvironment(world, gl)
  // The still picture is drawn once, so it takes the effects (bloom for a glow on a background, occlusion); where they cannot be made it is drawn plainly.
  const rig = makeRig(gl, world, camera, effectsOf(scene, true), SCENE_VIEW.width, SCENE_VIEW.height)
  if (rig) {
    rig.render()
    rig.dispose()
  } else gl.render(world, camera)
  const url = gl.domElement.toDataURL('image/png')
  dispose()
  return { ok: true, url }
}
