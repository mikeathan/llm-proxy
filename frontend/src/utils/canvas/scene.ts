import { CANVAS_MIN_SIZE, SCENE_COLOR, SCENE_SHAPE_ALIASES, SCENE_DEFAULT_CAMERA, SCENE_DEFAULT_COLOR, SCENE_DEFAULT_SIZE, SCENE_LIMIT, SCENE_MAX_OBJECTS, SCENE_ORIGIN, SCENE_SHAPES } from '../../constants/canvas'
import type { Scene, SceneObject, SceneResult, SceneShape, Vec3 } from '../../types/canvas'

// A scene is data, never code: the model describes solids as JSON and this checks every field into a fixed shape. Unknown
// fields are dropped, numbers are clamped, colours are a hex value or a colour word, and the count of solids is bounded.

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const clamp = (n: number) => Math.max(-SCENE_LIMIT, Math.min(SCENE_LIMIT, n))

/** A number or a list of three numbers as a Vec3; a single number fills all three; anything else is the fallback. */
function vec3(v: unknown, fallback: Vec3): Vec3 {
  if (typeof v === 'number' && Number.isFinite(v)) return [clamp(v), clamp(v), clamp(v)]
  if (Array.isArray(v) && v.length === 3 && v.every((n) => typeof n === 'number' && Number.isFinite(n))) {
    return [clamp(v[0] as number), clamp(v[1] as number), clamp(v[2] as number)]
  }
  return fallback
}

const color = (v: unknown): string => (typeof v === 'string' && SCENE_COLOR.test(v) ? v : SCENE_DEFAULT_COLOR)

/** A size is never zero or negative (an invisible or inside-out solid); `radius` and `height` are common words for it. */
const positive = (v: Vec3): Vec3 => [Math.max(CANVAS_MIN_SIZE, Math.abs(v[0])), Math.max(CANVAS_MIN_SIZE, Math.abs(v[1])), Math.max(CANVAS_MIN_SIZE, Math.abs(v[2]))]

/** The shape a model named: the shape field or `type`, in any case, with a few usual words (cube, ball) mapped to ours. */
function shapeOf(raw: Record<string, unknown>): SceneShape | null {
  const word = String(raw.shape ?? raw.type ?? '').toLowerCase()
  const shape = SCENE_SHAPE_ALIASES[word] ?? word
  return SCENE_SHAPES.includes(shape as SceneShape) ? (shape as SceneShape) : null
}

function object(raw: unknown): SceneObject | null {
  if (!isRecord(raw)) return null
  const shape = shapeOf(raw)
  if (!shape) return null
  return {
    shape,
    size: positive(vec3(raw.size, SCENE_DEFAULT_SIZE)),
    position: vec3(raw.position, SCENE_ORIGIN),
    rotation: vec3(raw.rotation, SCENE_ORIGIN),
    color: color(raw.color),
  }
}

export function parseScene(source: string): SceneResult {
  let data: unknown
  try {
    data = JSON.parse(source)
  } catch {
    return { ok: false, problem: 'The scene is not valid JSON.' }
  }
  if (!isRecord(data) || !Array.isArray(data.objects)) return { ok: false, problem: 'A scene needs an "objects" list.' }
  if (data.objects.length === 0) return { ok: false, problem: 'The scene has no objects.' }
  if (data.objects.length > SCENE_MAX_OBJECTS) return { ok: false, problem: `A scene holds at most ${SCENE_MAX_OBJECTS} objects.` }
  const objects = data.objects.map(object)
  if (objects.some((o) => o === null)) return { ok: false, problem: `Each object needs a shape: ${SCENE_SHAPES.join(', ')}.` }
  const background = typeof data.background === 'string' && SCENE_COLOR.test(data.background) ? data.background : null
  const scene: Scene = { background, camera: vec3(data.camera, SCENE_DEFAULT_CAMERA), objects: objects as SceneObject[] }
  return { ok: true, scene }
}
