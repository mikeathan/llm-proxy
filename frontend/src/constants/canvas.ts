import type { InjectionKey } from 'vue'
import type { CanvasExportFormat, CanvasKind, CanvasSource, SceneLighting, SceneMaterial, SceneShape } from '../types/canvas'

// Limits and words of the canvas renderer (ADR-0117). Everything a canvas draws came from a model, so each source is bounded.

/** The fence words that start a canvas in a reply, and what each draws. */
export const CANVAS_FENCES: ReadonlyMap<string, CanvasKind> = new Map<string, CanvasKind>([['svg', 'svg'], ['mermaid', 'mermaid'], ['scene', 'scene']])

/** The source a model or a file may give one canvas, in characters (an <img> draws it sandboxed, so this only guards the page's speed); a renderer's own output is not held to it. */
export const CANVAS_MAX_SOURCE = 256000
/** A scene's most solids. */
export const SCENE_MAX_OBJECTS = 200
export const SCENE_SHAPES: readonly SceneShape[] = ['box', 'sphere', 'cylinder', 'cone', 'torus', 'plane']
/** The extra shapes a message about a scene is taught (the contract's topics); `chart` is expanded into a group when the scene is read. */
export const SCENE_TOPIC_SHAPES: readonly string[] = ['group', 'text', 'extrude', 'lathe', 'tube', 'chart']
/** How deep groups nest, how long a label is, how many labels, and the longest outline, curve, path and chart. */
export const SCENE_MAX_DEPTH = 3
export const SCENE_MAX_TEXT = 40
export const SCENE_MAX_LABELS = 50
export const SCENE_MAX_POINTS = 64
export const SCENE_MAX_PATH = 32
export const SCENE_MAX_VALUES = 50
/** A lap of a path takes this long (seconds) unless the scene says; it is held between the least and the most. */
export const SCENE_PATH_DURATION = { fallback: 8, min: 1, max: 600 } as const
export const SCENE_LABEL_COLOR = '#ffffff'
/** A pie's wedges and a bar chart's bars take these in turn unless the chart names a colour. */
export const SCENE_CHART_COLORS: readonly string[] = ['#4e79a7', '#f28e2b', '#e15759', '#76b7b2', '#59a14f', '#edc948', '#b07aa1', '#ff9da7']
/** From this many solids a scene is drawn with the coarse round counts (no rounded boxes, fewer segments). */
export const SCENE_HEAVY_OBJECTS = 60
/** The surface words a model is taught (backend/.../prompts/scene_contract.json holds the same, scenePrompt.test.ts checks); a solid with none is `satin`. */
export const SCENE_MATERIALS: readonly SceneMaterial[] = ['matte', 'glossy', 'metal', 'glass', 'glow']
export const SCENE_DEFAULT_MATERIAL: SceneMaterial = 'satin'
export const SCENE_LIGHTINGS: readonly SceneLighting[] = ['studio', 'sunset', 'night']
export const SCENE_DEFAULT_LIGHTING: SceneLighting = 'studio'
/** The least opacity a solid may have: below this it is not seen at all. */
export const SCENE_MIN_OPACITY = 0.1
/** A scene's numbers are kept within this magnitude so a typo cannot make a huge or infinite solid. */
export const SCENE_LIMIT = 1000
export const SCENE_DEFAULT_CAMERA = [4, 3, 6] as const
export const SCENE_DEFAULT_SIZE = [1, 1, 1] as const
export const SCENE_ORIGIN = [0, 0, 0] as const
export const SCENE_DEFAULT_COLOR = 'steelblue'
/** Colours a scene may use: a hex value or a plain colour word. Anything else falls back to the default. */
export const SCENE_COLOR = /^(#[0-9a-fA-F]{3,8}|[a-zA-Z]{3,20})$/

export const CANVAS_LABELS: Readonly<Record<CanvasKind, string>> = { svg: 'SVG picture', mermaid: 'Diagram', scene: '3D scene' }
export const CANVAS_TOO_LARGE = 'This drawing is too large to show. Its source is below.'
export const CANVAS_NOT_SVG = 'This is not a valid SVG picture, so it is shown as text.'
export const CANVAS_DRAWING = 'Drawing…'
/** The longest title the server accepts on a canvas card (`MaxNameLen` in core/dashboard). */
export const CANVAS_TITLE_MAX = 40
export const CANVAS_PIN_LABEL = 'Pin to dashboard'
export const CANVAS_PINNED_LABEL = 'Pinned'
export const CANVAS_SOURCE_LABEL = 'Source'
export const CANVAS_MERMAID_FAILED = 'The diagram could not be drawn. Its source is below.'
export const sceneSkippedNote = (n: number) => `${n} ${n === 1 ? 'object' : 'objects'} with no known shape ${n === 1 ? 'was' : 'were'} left out.`
export const CANVAS_SCENE_NO_WEBGL = 'This browser cannot draw 3D scenes.'
/** The scene picture's size in pixels and its field of view. */
export const SCENE_VIEW = { width: 1040, height: 650, fov: 45 } as const
/** A live scene turns by itself at this OrbitControls speed (about 40 seconds a turn) until touched; at most SCENE_LIVE_MAX run at once (a browser allows few WebGL contexts). */
export const SCENE_AUTO_SPIN = 1.5
/** The fastest a solid may spin or orbit, in degrees per second: more than this strobes instead of moving. */
export const SCENE_MAX_SPEED = 360
export const SCENE_LIVE_MAX = 2
/** A turn button moves the view this many degrees. */
export const SCENE_TURN_STEP = 45
export const SCENE_DRAG_HINT = '3D scene: drag to turn it, pinch or use the buttons to zoom'
/** A zoom button scales the distance by this; the view may come to SCENE_ZOOM_MIN and go to SCENE_ZOOM_MAX times the framed distance. */
export const SCENE_ZOOM_STEP = 1.25
export const SCENE_ZOOM_MIN = 0.25
export const SCENE_ZOOM_MAX = 3
/** The aspect the scene is framed for; a narrower view (a phone held upright) is pulled back by the ratio, up to SCENE_FIT_MAX, so the sides are not cut off. */
export const SCENE_FRAME_ASPECT = SCENE_VIEW.width / SCENE_VIEW.height
export const SCENE_FIT_MAX = 4
/** How long the "scroll to zoom" hint stays up, in milliseconds. */
export const SCENE_HINT_MS = 1500
export const SCENE_WHEEL_HINT = 'Ctrl or ⌘ + scroll to zoom'
export const SCENE_ZOOM_IN = 'Zoom in'
export const SCENE_ZOOM_OUT = 'Zoom out'
export const SCENE_RESET = 'Reset view'
export const SCENE_TOP = 'Top view'
// A hair off straight down: a camera looking exactly along its own up vector has no sideways, so lookAt and the orbit controls degenerate.
export const SCENE_TOP_TILT = 0.001
export const SCENE_EXPAND = 'Expand'
export const SCENE_CLOSE = 'Close'
/** The id of the element the app mounts on (index.html); it is made inert while an expanded scene is open. */
export const APP_ROOT_ID = 'app'
export const SCENE_EXPANDED_LABEL = '3D scene, expanded'
export const SCENE_TURN_LEFT = 'Turn left'
export const SCENE_TURN_RIGHT = 'Turn right'
export const CANVAS_CACHE_MAX = 40
/** The card id of a pinned canvas starts with this; the server enforces the same prefix. */
export const CANVAS_CARD_PREFIX = 'canvas-'
/** The server's limit on pinned canvases across the layout. */
export const CANVAS_MAX_CARDS = 8
export const CANVAS_PIN_FOLDER = 'canvases'
export const CANVAS_FILE_SUFFIX: Readonly<Record<CanvasKind, string>> = { svg: '.svg', mermaid: '.mmd', scene: '.scene.json' }
export const CANVAS_PINNED_TOAST = 'Pinned to the dashboard Home'
export const CANVAS_PIN_FAILED = 'The canvas could not be pinned.'
export const CANVAS_PIN_FULL = `The dashboard holds at most ${CANVAS_MAX_CARDS} pinned canvases. Remove one first.`
export const CANVAS_FILE_GONE = 'The file this card draws is gone or empty.'
export const CANVAS_CARD_COLS = 6
/** The assistant chat provides how a canvas in an answer is pinned to the dashboard; an answer elsewhere (a report) has none and offers no Pin. */
export const CANVAS_PIN: InjectionKey<(canvas: CanvasSource) => Promise<boolean>> = Symbol('canvas-pin')
export const CANVAS_DOWNLOAD_LABEL = 'Download'
export const CANVAS_MIN_SIZE = 0.01
/** Words a model may use for a shape, mapped to the ones the scene knows. Held equal to backend/internal/core/assistant/prompts/scene_contract.json by scenePrompt.test.ts. */
export const SCENE_SHAPE_ALIASES: Readonly<Record<string, string>> = {
  cube: 'box', cuboid: 'box', block: 'box', brick: 'box', ball: 'sphere', circle: 'sphere', globe: 'sphere', orb: 'sphere', ellipsoid: 'sphere',
  ring: 'torus', donut: 'torus', tube: 'cylinder', pipe: 'cylinder', disc: 'cylinder', disk: 'cylinder', pyramid: 'cone',
}
/** How much room round the scene the camera leaves (1 is edge to edge). */
export const SCENE_FRAME_MARGIN = 0.85
/** From this many solids a far-off solid may be cropped; one is far off when its reach is this many times the middle solid's (frameOf). */
export const SCENE_FRAME_MIN_OBJECTS = 12
export const SCENE_FRAME_OUTLIER = 3
/** Words a model uses for a surface or a light, mapped to ours. Held equal to the contract by scenePrompt.test.ts. */
export const SCENE_MATERIAL_ALIASES: Readonly<Record<string, string>> = {
  rough: 'matte', flat: 'matte', shiny: 'glossy', plastic: 'glossy', polished: 'glossy', ceramic: 'glossy', metallic: 'metal', chrome: 'metal', steel: 'metal',
  transparent: 'glass', clear: 'glass', crystal: 'glass', emissive: 'glow', neon: 'glow', lamp: 'glow', light: 'glow',
}
export const SCENE_LIGHTING_ALIASES: Readonly<Record<string, string>> = {
  default: 'studio', day: 'studio', daylight: 'studio', bright: 'studio', dusk: 'sunset', evening: 'sunset', warm: 'sunset', dawn: 'sunset', dark: 'night', moon: 'night', moonlight: 'night',
}

/** The workspace save (no pin): the assistant chat provides it, and answers the saved path, or null when it failed. */
export const CANVAS_SAVE: InjectionKey<(canvas: CanvasSource) => Promise<string | null>> = Symbol('canvas-save')
export const CANVAS_SAVE_LABEL = 'Save to workspace'
export const CANVAS_SAVED_TOAST = (path: string) => `Saved to ${path}`
export const CANVAS_SAVE_FAILED = 'The canvas could not be saved.'
/** What each kind can be exported as besides its own Download (the picture): a model file for a scene, a PNG for a drawing, and always the source, which can be loaded again. */
export const CANVAS_EXPORTS: Readonly<Record<CanvasKind, readonly CanvasExportFormat[]>> = { scene: ['glb', 'obj', 'stl', 'source'], svg: ['png', 'source'], mermaid: ['png', 'source'] }
export const CANVAS_EXPORT_LABELS: Readonly<Record<CanvasExportFormat, string>> = { glb: 'GLB', obj: 'OBJ', stl: 'STL', png: 'PNG', source: 'Source' }
export const canvasExportTitle = (format: CanvasExportFormat) => format === 'source' ? 'Download the source file, which can be loaded again' : `Download as ${CANVAS_EXPORT_LABELS[format]}`
export const CANVAS_EXPORT_FAILED = 'The canvas could not be exported.'
/** A PNG of a drawing is this many times its own pixel size, so it stays sharp. */
export const CANVAS_PNG_SCALE = 2
