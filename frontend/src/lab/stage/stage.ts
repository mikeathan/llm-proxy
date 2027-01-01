import * as three from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import { shadowReachOf } from './shadowReach'
import { aimKeyLight, configureRenderer, environmentFor, KEY_TURN } from '../../utils/canvas/sceneLook'
import { floorOf } from '../camera/cameraFloor'
import { ballOf, frameCamera, isBackdrop, nearOf, pointsOf, thingsOf } from '../camera/framing'
import { flightOf } from '../camera/flight'
import { holding, keepWhileRun, sceneCameraOf } from '../camera/hold'
import { steadyLights } from './lights'
import { lowPoly } from '../looks/lowPoly'
import { marksOf } from '../looks/marks'
import { ownerMoves, quietly, watchListeners } from '../camera/ownerMoves'
import { meterOf } from './meter'
import { paceOf, startOf } from './pace'
import { restOf, shaderOf } from './rest'
import { LOWEST_SUN } from '../sky/skyChange'
import { stageLight } from './stageLight'
import { offerPicture } from './picture'
import { hearRoom, pictureHeight } from '../page/room'
import { addViewTools } from './stageView'
import { breakTies } from './ties'
import { keepHues } from './tones'
import { isSmall } from '../small'
import { pressesOf } from '../touch/press'
import { touchOf } from '../touch/touch'
import { showHidden } from './warm'
import { zoomToThings } from '../camera/zoom'
import type { SceneRig } from '../../types/canvas'
import type { LabFrameClock, LabSceneShares, LabStage, LabStageOptions, LabStep } from '../../types/lab'

// The stage of the Lab's frame (ADR-0188): renderer, camera, light, shadows, dragging, resizing and the loop, taken off the experiment's script. Its look is
// that of the chat's scenes (ADR-0128). It keeps its speed by itself: a computer that cannot keep up is given fewer pixels, not fewer pictures.

const DEFAULT_HEIGHT = 560
const BACKGROUND = '#10141c'
const MAX_PIXEL_RATIO = 2
/** The longest step of time a frame may stand for, so that a page that was in the background does not jump. */
const MAX_STEP = 0.05
const FIRST_STEP = 1 / 60
/** Another shape of the picture, and not a bar that came or went. */
const RESHAPED = 0.02
const MAX_HAND_STEP = 0.3
/** The most a scene that turns by itself turns in one picture, in seconds of the clock: more than it takes at the highest speed. */
const MAX_TURN_STEP = 0.25
const VIEW_ANGLE = 45
const NEAR = 0.05
const FAR = 5000
/** Near (nearOf) and far follow how far off the camera stands: fixed ones make surfaces flicker through each other in a city of kilometres, or cut it off. */
const FAR_SHARE = 50
const REACH_CHANGE = 1.2
/** How long a stage goes on drawing after something happened, for what follows by itself: the view coming to rest, a change the page makes a little later. */
const AWAKE_MS = 500
/** A still stage is drawn this often all the same, for a change nothing here could see. New shapes are given their shadow and their place in depth as often. */
const STILL_MS = 1000
/** Below this share of the dots a stage started with, its device cannot keep up (pace.ts). */
const SHADOWS_REST = 0.8
/** The share of a land's side that is lit with shadows, from the middle. */
const LAND_LIT = 0.55
const VIEW_FROM = new three.Vector3(0.45, 0.4, 1).normalize()

type Glow = (gl: three.WebGLRenderer, scene: three.Scene, camera: three.PerspectiveCamera, width: number, height: number) => SceneRig | null
type Shade = (...of: [...Parameters<Glow>, off: () => number]) => SceneRig | null

// A stage draws only while something may have changed (ADR-0188). The page may move its scene without telling the stage, from a control, a timer or a loop of
// its own, so each of those wakes every stage; what the page does in them is not looked at.
// The clock of the frame (clock.ts) says when time passes; the stage itself draws by the real one, so that a picture that stands still can be turned. A page
// with a code pad has no such clock.
const clock = (globalThis as { labClock?: LabFrameClock }).labClock
const realNow = clock?.now ?? (() => performance.now())
const nextFrame = clock?.nextFrame ?? globalThis.requestAnimationFrame?.bind(globalThis)
let awakeUntil = 0
const wake = () => { awakeUntil = realNow() + AWAKE_MS }
const pageFrame = globalThis.requestAnimationFrame?.bind(globalThis)
function watchPage() {
  for (const name of ['pointerdown', 'pointermove', 'pointerup', 'wheel', 'click', 'input', 'change', 'keydown', 'message']) window.addEventListener(name, wake, { capture: true, passive: true })
  window.requestAnimationFrame = (step) => pageFrame((now) => { wake(); step(now) })
  for (const name of ['setTimeout', 'setInterval'] as const) {
    const start = window[name].bind(window) as (run: () => void, ms?: number) => number
    const watched = (run: TimerHandler, ms?: number, ...given: unknown[]) => start(() => {
      wake()
      if (typeof run === 'function') run(...given)
      else (0, eval)(run)
    }, ms)
    Object.assign(window, { [name]: watched })
  }
}
let watching = false

/** Lets the solids throw and catch shadows; what is see-through or lit by itself throws none. */
function giveShadows(scene: three.Scene) {
  scene.traverse((o) => {
    const mesh = o as three.Mesh
    if (!mesh.isMesh || o.userData.shadowed || isBackdrop(o)) return
    o.userData.shadowed = true
    const [material] = [mesh.material].flat()
    if (!material || material instanceof three.MeshBasicMaterial || material instanceof three.ShaderMaterial) return
    mesh.receiveShadow = true
    mesh.castShadow = !material.transparent
  })
}

export function stage3d(host: Element, options: LabStageOptions = {}): LabStage {
  let stage!: LabStage
  // What is listened for here is the stage's own, and no sign that the page uses the keys or the presses itself (ownerMoves.ts).
  quietly(() => { stage = makeStage(host, options) })
  return stage
}
/** Waits for the graphics card to be done: a browser's finish() does not, and a point read back does. */
const waitFor = (renderer: three.WebGLRenderer) => {
  const gl = renderer.getContext()
  gl.readPixels(0, 0, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array(4))
}
/** A graphics card that is only the processor in disguise is not asked for more than it has to do. */
const softwareGl = (renderer: three.WebGLRenderer) => {
  const gl = renderer.getContext()
  const info = gl.getExtension('WEBGL_debug_renderer_info')
  return /swiftshader|llvmpipe|software/i.test(String(info ? gl.getParameter(info.UNMASKED_RENDERER_WEBGL) : ''))
}
function makeStage(host: Element, options: LabStageOptions): LabStage {
  if (!watching) {
    watching = true
    watchPage()
    watchListeners()
  }
  wake()
  const ownHeight = options.height || DEFAULT_HEIGHT
  let height = ownHeight
  const box = document.createElement('div')
  box.style.position = 'relative'
  const canvas = document.createElement('canvas')
  canvas.dataset.labStage = ''
  canvas.style.cssText = `display:block;width:100%;height:${height}px`
  box.appendChild(canvas)
  host.appendChild(box)
  const renderer = new three.WebGLRenderer({ canvas, antialias: true })
  configureRenderer(renderer)
  keepHues(renderer)
  const sharpest = Math.min(MAX_PIXEL_RATIO, window.devicePixelRatio || 1)
  const start = startOf(sharpest, isSmall())
  let ratio = start
  const meter = meterOf()
  renderer.setPixelRatio(ratio)
  const scene = new three.Scene()
  scene.background = new three.Color(options.background || BACKGROUND)
  const shares = scene.userData as LabSceneShares
  const plain = scene.background
  shares.setting = { light: options.light ?? 'studio', get plain() { return !options.background && scene.background === plain } }
  const camera = new three.PerspectiveCamera(VIEW_ANGLE, 1, NEAR, FAR)
  const controls = new OrbitControls(camera, canvas)
  controls.enableDamping = true
  // A scene that turns by itself turns by the time that passed (tick). Asked without it, as by a change of the view, it does not turn at all.
  const turnBy = controls.update.bind(controls)
  /** While the page's own code runs off a view that is held, its updates would use up part of a drag's glide, which is then put back: a drag turned half as far. */
  let keptOff = false
  controls.update = (dt = 0) => (keptOff ? false : turnBy(dt))
  const lights = stageLight(scene, () => environmentFor(renderer), options.light)

  let fitted = false
  const steps: LabStep[] = []
  const stage: LabStage = {
    scene, camera, controls, renderer, sun: lights.sun, paused: false,
    onFrame: (step) => {
      steps.push(step)
      if (steps.length === 1) clock?.onStep(pass)
    },
    onRestart: (run) => clock?.onRestart(run),
    onPress: (run) => quietly(() => presses.add(run)),
    fit: (subject, from = VIEW_FROM) => { if (allowed()) lookFrom(from, subject) },
    fly: (to, target, seconds) => travel(() => flight.fly(to, target, seconds)),
    follow: (what, from, seconds) => travel(() => flight.follow(what, from, seconds)),
  }
  /** A place of the window as a place of the picture, -1 to 1 each way. */
  const placeOf = (x: number, y: number) => {
    const r = canvas.getBoundingClientRect()
    return new three.Vector2(((x - r.left) / r.width) * 2 - 1, 1 - ((y - r.top) / r.height) * 2)
  }
  const touch = touchOf(stage)
  const presses = pressesOf(canvas, { find: touch.find, placeOf, wake })
  /** For a sky (effects.ts), which is made while the page's script runs, before the first picture. */
  shares.daylight = (bright) => {
    lights.daylight(bright)
    stage.sun = lights.sun
  }
  const flight = flightOf(stage)
  /** The last travel asked for, made again when the owner lets the scene move the view. */
  let wanted: (() => void) | undefined
  const view = sceneCameraOf(() => flight.stop(), undefined, () => { if (placed && !shares.held) wanted?.() })
  /** Whether the opening view is in place: from then on the scene moves the camera only where the owner lets it (hold.ts). */
  let placed = false
  const stays = () => placed && view.stays
  shares.stays = stays
  /** Whether the scene may move the view just now; one it may not is told of, for the switch to be shown. */
  const allowed = () => {
    if (shares.held) return false
    if (!stays()) return true
    view.tried()
    return false
  }
  /** Runs the page's own code off a view it may not move. */
  const keeping = (run: () => void) => {
    const held = !!shares.held || stays()
    keptOff = held
    try {
      if (holding(camera, controls.target, held, run) && !shares.held) view.tried()
    } finally {
      keptOff = false
    }
  }
  /** The travels a page asks for as it is built are those of its start, and are made again at each. */
  const firstTravels: (() => void)[] = []
  let travels = false
  const travel = (go: () => void) => {
    if (!travels) stage.onFrame(() => {})
    travels = true
    // They begin once the camera has its first place, which is the whole scene where the page gave none.
    if (!fitted) return void firstTravels.push(go)
    settle()
    wanted = go
    if (allowed()) go()
  }
  controls.addEventListener('start', () => flight.hold())
  /** A view that still glides from a drag would carry on from wherever it is put: without damping, one update uses up what is left of it. */
  const settle = () => {
    const glides = controls.enableDamping
    controls.enableDamping = false
    controls.update()
    controls.enableDamping = glides
  }
  /** The last view that was made to fit, and where it put the camera: while that stands there, it is fitted anew to a picture of another shape. */
  let fit: { from: three.Vector3; subject?: three.Object3D; of: typeof pointsOf; place: three.Vector3 } | null = null
  const lookFrom = (from: three.Vector3, subject?: three.Object3D, of = pointsOf) => {
    flight.stop()
    settle()
    const target = frameCamera(camera, of(subject ?? scene), from)
    if (!target) return
    controls.target.copy(target)
    controls.update()
    fit = { from: from.clone(), subject, of, place: camera.position.clone() }
  }
  const ball = () => ballOf(pointsOf(scene))
  /** What the shadows are made sharp over: the things, not a water that is far wider (thingsOf). */
  const shaded = () => ballOf(thingsOf(scene))
  let opening: { camera: three.Vector3; target: three.Vector3 } | null = null
  /** Where the travels of its start set out from. */
  let before: { camera: three.Vector3; target: three.Vector3 } | null = null
  const reset = () => {
    if (!opening) return stage.fit()
    flight.stop()
    settle()
    camera.position.copy(opening.camera)
    controls.target.copy(opening.target)
    controls.update()
  }
  /** Where a change of the view would put the camera, to go there softly. */
  const softly = (change: () => void) => {
    const [place, target] = [camera.position.clone(), controls.target.clone()]
    change()
    const to = { place: camera.position.clone(), target: controls.target.clone() }
    camera.position.copy(place)
    controls.target.copy(target)
    controls.update()
    moves.go(to.place, to.target)
  }
  keepWhileRun(keeping)
  // The page's own onRestart runs between these two, and may set the camera.
  let kept: (() => void) | null = null
  clock?.beforeRestart(() => {
    if (!shares.held && !stays()) return
    const [place, turn, at] = [camera.position.clone(), camera.quaternion.clone(), controls.target.clone()]
    kept = () => { camera.position.copy(place); camera.quaternion.copy(turn); controls.target.copy(at) }
  })
  clock?.afterRestart(() => {
    kept?.()
    kept = null
  })
  const floor = floorOf(stage, options.below)
  shares.topAt = floor.surfaceAt
  const moves = ownerMoves({ scene, camera, controls, canvas }, {
    floor, wake, reset: () => softly(reset), dolly: (by) => { if (by < 1) aim(); controls.dollyIn(by) },
    take: () => { flight.hold(); settle() },
  })
  let low = options.poly === 'low'
  const drawLow = lowPoly()
  const aim = zoomToThings(stage, () => (opening ? opening.camera.distanceTo(opening.target) : Infinity))
  const stillOn = addViewTools(box, stage, { aim, take: () => { moves.stop(); flight.hold() }, reset: () => softly(reset), look: (from) => softly(() => lookFrom(from, undefined, thingsOf)), wake, floor, speed: meter.watch, hold: (on) => { shares.held = on; if (on) flight.stop() }, touch, placeOf, taps: presses.take, grab: options.grab === true, ...(options.poly ? {} : { lower: (on) => { low = on } }) })
  const home = { camera: camera.position.clone(), target: controls.target.clone() }
  const moved = () => !camera.position.equals(home.camera) || !controls.target.equals(home.target)

  let rig: SceneRig | null = null
  steadyLights(scene)
  const marks = marksOf(scene)
  const draw = () => {
    marks.keep()
    floor.keep()
    reach()
    const plain = () => { if (rig) rig.render(); else renderer.render(scene, camera) }
    const picture = () => {
      plain()
      if (fine) shade?.(canvas.clientWidth || height, height, plain)
    }
    if (low) drawLow(scene, picture)
    else picture()
  }
  offerPicture(canvas, () => {
    if (fitted) draw()
    return fitted
  })
  let sized = ''
  /** The stage rests: the picture has all the pixels and, on a computer that is quick enough, a shade where things meet. */
  let fine = false
  // A glow is drawn through pictures of its own, and leaves the screen no depths to lay a shade by.
  const shade = isSmall() || options.glow || softwareGl(renderer) ? null : shaderOf(() => (globalThis as { labShade?: Shade }).labShade?.(renderer, scene, camera, canvas.clientWidth || height, height, () => camera.position.distanceTo(controls.target)) ?? null, realNow, () => waitFor(renderer))
  const resting = restOf(camera, controls.target)
  const size = () => {
    const width = canvas.clientWidth || host.clientWidth || height
    // The first size is reported once more by the observer: making all of it twice would only delay the first picture.
    const pixels = fine ? sharpest : ratio
    if (sized === `${width}/${height}/${pixels}`) return
    sized = `${width}/${height}/${pixels}`
    renderer.setPixelRatio(pixels)
    renderer.setSize(width, height, false)
    const reshaped = Math.abs(camera.aspect - width / height) > RESHAPED
    camera.aspect = width / height
    camera.updateProjectionMatrix()
    // Not one that is on its way somewhere: fitted anew, the flight or the follow would be ended.
    if (reshaped && fitted && !shares.held && !flight.flies && fit?.place.equals(camera.position)) {
      const opened = !!opening?.camera.equals(camera.position)
      lookFrom(fit.from, fit.subject, fit.of)
      if (opened) opening = { camera: camera.position.clone(), target: controls.target.clone() }
    }
    if (options.glow) {
      if (rig) rig.resize(width, height)
      else rig = (globalThis as { fx?: { glow: Glow } }).fx?.glow(renderer, scene, camera, width, height) ?? null
    }
    // A new size empties the canvas after this frame's own drawing: drawn again at once, or the stage blinks while a window is resized.
    if (fitted) draw()
  }
  new ResizeObserver(size).observe(canvas)
  size()
  hearRoom((room, most, grow) => {
    height = pictureHeight(ownHeight, room, document.body.getBoundingClientRect().height - canvas.clientHeight, most, grow)
    canvas.style.height = `${height}px`
    size()
  })
  controls.addEventListener('change', wake)

  const pace = paceOf(start, sharpest)
  const keepUp = (ms: number) => {
    const next = pace(ms)
    if (next === ratio) return
    ratio = next
    // What grows is thinned only below where it started: fewer pixels of choice take no tree away.
    shares.pace = Math.min(1, ratio / start)
    size()
  }
  // Only while the page has not set its own.
  let [near, far] = [NEAR, FAR]
  const reach = () => {
    if (camera.near !== near || camera.far !== far) return
    const off = camera.position.distanceTo(controls.target)
    const [wantNear, wantFar] = [Math.max(NEAR / 10, nearOf(off, floor.height(), shares.land?.metre)), Math.max(FAR, off * FAR_SHARE)]
    if (wantNear / near < REACH_CHANGE && near / wantNear < REACH_CHANGE && wantFar / far < REACH_CHANGE && far / wantFar < REACH_CHANGE) return
    camera.near = near = wantNear
    camera.far = far = wantFar
    camera.updateProjectionMatrix()
  }

  /** What the light and its shadows reach: on a land, what grows round the scene as well. */
  const lit = (around: ReturnType<typeof ball>) => around && { ...around, radius: Math.max(around.radius, (shares.land?.size ?? 0) * LAND_LIT) }
  let warmed = false
  const warmUp = () => {
    warmed = true
    const hide = showHidden(scene)
    if (!hide) return
    try { draw() } finally { hide() }
  }
  let last = 0
  let drawn = 0
  let shadowed = -Infinity
  let time = 0
  let stepped = false
  /** The page's own time at the picture before: it stands still when the clock does. */
  let pageAt = performance.now()
  const pass = (dt: number) => {
    if (!fitted || stage.paused) return
    time += dt
    stepped = true
    // One that fails is told of, and holds up none of the others: the water, the city and the rest go on.
    keeping(() => {
      for (const step of steps) try { step(dt, time) } catch (e) { globalThis.reportError(e) }
    })
    keeping(() => flight.step(dt))
    placed = true
  }
  /** The steps of a picture that then stands still: a lake finds its hollow one step after its walls stand. */
  const still = () => {
    pass(FIRST_STEP)
    if (shares.unsettled?.()) pass(FIRST_STEP)
  }
  // As when it was opened: the time from 0, and one step that puts things in their place.
  clock?.beforeRestart(() => {
    if (!travels) return
    moves.stop()
    if (shares.held || stays()) return
    reset()
    if (before) { camera.position.copy(before.camera); controls.target.copy(before.target) }
    for (const go of firstTravels) go()
  })
  clock?.afterRestart(() => {
    time = 0
    still()
    wake()
  })
  /** Lays the shadows where they are looked at (shadowReach.ts). */
  let followShadow: ((target: three.Vector3, off: number) => boolean) | null = null
  /** When the shadows were last drawn. */
  let cast = -Infinity
  /** Whether the last picture kept the shadows of the one before to save time. */
  let rested = false
  const tick = (now: number) => {
    // The first picture is one of a scene that has all it needs.
    if (!fitted && clock?.waiting) return nextFrame(tick)
    const gap = now - last
    const dt = Math.min(MAX_STEP, gap / 1000 || 0)
    last = now
    if (!fitted) {
      fitted = true
      lights.giveWay()
      const { sun, look } = lights
      stage.sun = sun
      const around = lit(shaded())
      if (look && sun && around) {
        // A sky with a sun in it (effects.ts) says where the light comes from.
        const from = sun.userData.from as three.Vector3 | undefined
        if (from) aimKeyLight(sun, Math.max(LOWEST_SUN, three.MathUtils.radToDeg(Math.asin(from.y))), around, Math.atan2(from.x, from.z) - KEY_TURN)
        else aimKeyLight(sun, look.elevation, around, Math.atan2(VIEW_FROM.x, VIEW_FROM.z))
        followShadow = shadowReachOf(sun, around)
      }
      // A script that placed the camera or its target meant it.
      if (!moved()) stage.fit()
      floor.seeOver()
      before = { camera: camera.position.clone(), target: controls.target.clone() }
      for (const go of firstTravels) go()
      // Where the scene may not move the view it opens at the end of its flight.
      if (view.stays && flight.flies && !flight.follows) {
        flight.arrive()
        view.tried()
      }
      opening = { camera: camera.position.clone(), target: controls.target.clone() }
      // Many pages put their things in place only as they move them: one step makes the picture that then stands still.
      if (clock) still()
    }
    if (!clock) pass(dt)
    if (moves.goes) {
      // The hand's own time: on a slow computer it takes larger steps and arrives as soon.
      moves.step(Math.min(MAX_HAND_STEP, gap / 1000 || 0))
      wake()
    }
    const passed = Math.max(0, performance.now() - pageAt) / 1000
    pageAt += passed * 1000
    // One that turns by itself is the scene moving the view as well.
    const turns = controls.autoRotate
    if (turns && passed > 0 && !allowed()) controls.autoRotate = false
    controls.update(Math.min(MAX_TURN_STEP, passed))
    controls.autoRotate = turns
    // A loop of the page's own may move its scene as a step does, and nothing here can see whether it did.
    const moving = (stepped && steps.length > 0) || (passed > 0 && !!clock?.loops)
    stepped = false
    const { rests, turned } = resting(now, moving || moves.goes)
    // Hurrying to a place in time is slow on purpose: it says nothing about the computer.
    if ((moving || (turned && drawn >= now - gap - 0.5)) && !clock?.seeking) {
      meter.timed(gap, ratio, sharpest)
      keepUp(gap)
    }
    if (rests !== fine) {
      fine = rests
      size()
      drawn = -Infinity
    }
    if (moving || now < awakeUntil || now - drawn >= STILL_MS) {
      if (now - shadowed >= STILL_MS) {
        shadowed = now
        giveShadows(scene)
        breakTies(scene)
        marks.look()
        stillOn()
      }
      drawn = now
      const relaid = followShadow?.(controls.target, camera.position.distanceTo(controls.target)) ?? false
      if (!warmed) warmUp()
      // Where only the view goes round what stands, the shadows are as they were; they are drawn anew as often as a still picture is all the same.
      const still = turned && !moving && !relaid && now - cast < STILL_MS
      // Where the pictures were too slow, shadows are drawn anew with every other one: they lag what moves by one picture, and cost half.
      rested = !still && !rested && !relaid && (shares.pace ?? 1) < SHADOWS_REST
      const kept = still || rested
      if (!kept) cast = now
      // A page may have set its shadows to be drawn only when it says so: that stays.
      const asked = renderer.shadowMap.autoUpdate
      renderer.shadowMap.autoUpdate = asked && !kept
      draw()
      renderer.shadowMap.autoUpdate = asked
    }
    nextFrame(tick)
  }
  nextFrame(tick)
  return stage
}
