import { CANVAS_MIN_SIZE, SCENE_DEFAULT_LIGHTING, SCENE_DEFAULT_MATERIAL, SCENE_LIGHTINGS, SCENE_LIGHTING_ALIASES, SCENE_MATERIALS, SCENE_MATERIAL_ALIASES, SCENE_MIN_OPACITY, SCENE_MAX_DEPTH, SCENE_MAX_LABELS, SCENE_MAX_POINTS, SCENE_LABEL_COLOR, SCENE_TOPIC_SHAPES, SCENE_MAX_SPEED, SCENE_COLOR, SCENE_SHAPE_ALIASES, SCENE_DEFAULT_CAMERA, SCENE_DEFAULT_COLOR, SCENE_DEFAULT_SIZE, SCENE_LIMIT, SCENE_MAX_OBJECTS, SCENE_ORIGIN, SCENE_SHAPES } from '../../constants/canvas'
import type { ParseBudget, Scene, SceneLighting, SceneMaterial, SceneObject, SceneResult, SceneShape, Vec3 } from '../../types/canvas'
import { expandChart } from './sceneChart'
import { cleanText, pathOf, pointsOf } from './sceneExtras'

// A scene is data, never code: the model describes solids as JSON and this checks every field into a fixed shape. Unknown
// fields are dropped, an object with no known shape is left out (the rest are drawn), numbers are clamped, colours are a hex value or a colour word, and the count of solids is bounded.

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

/** A speed in degrees per second: a finite number within the limit; anything else is no motion. */
const speed = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? Math.max(-SCENE_MAX_SPEED, Math.min(SCENE_MAX_SPEED, v)) : 0)

/** A spin: three speeds about the solid's own axes, or one number for a turn about its vertical axis. */
function spin(v: unknown): Vec3 {
  if (typeof v === 'number') return [0, speed(v), 0]
  if (Array.isArray(v) && v.length === 3) return [speed(v[0]), speed(v[1]), speed(v[2])]
  return SCENE_ORIGIN
}

/** A size is never zero or negative (an invisible or inside-out solid). Only `size` is read: a sphere, cylinder or cone is as wide as its first number. */
const positive = (v: Vec3): Vec3 => [Math.max(CANVAS_MIN_SIZE, Math.abs(v[0])), Math.max(CANVAS_MIN_SIZE, Math.abs(v[1])), Math.max(CANVAS_MIN_SIZE, Math.abs(v[2]))]

/** A word the model wrote, in any case, as one of `words` (or through `aliases`); only own entries count, so a word like "constructor" is never a hit. Anything else is null. */
function word<T extends string>(v: unknown, words: readonly T[], aliases: Readonly<Record<string, string>>): T | null {
  if (typeof v !== 'string') return null
  const w = v.trim().toLowerCase()
  const named = Object.prototype.hasOwnProperty.call(aliases, w) ? (aliases[w] as string) : w
  return (words as readonly string[]).includes(named) ? (named as T) : null
}

/** A surface the scene knows, else the usual satin. */
const material = (v: unknown): SceneMaterial => word(v, SCENE_MATERIALS, SCENE_MATERIAL_ALIASES) ?? SCENE_DEFAULT_MATERIAL
const lighting = (v: unknown): SceneLighting => word(v, SCENE_LIGHTINGS, SCENE_LIGHTING_ALIASES) ?? SCENE_DEFAULT_LIGHTING

/** Whether solids stand on a ground: yes unless the model wrote false (or the word, or 0). */
const ground = (v: unknown): boolean => !(v === false || v === 0 || (typeof v === 'string' && /^(false|no|none|off)$/i.test(v.trim())))

/** An opacity from SCENE_MIN_OPACITY to 1; a number out of range is held to it, anything else is solid. */
const opacity = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? Math.max(SCENE_MIN_OPACITY, Math.min(1, v)) : 1)

/** The word a model gave for a shape: the shape field or `type`, in any case, with a few usual words (cube, ball) mapped to ours. `chart` is a macro, not a shape. */
function shapeOf(raw: Record<string, unknown>): SceneShape | 'chart' | null {
  const word = String(raw.shape ?? raw.type ?? '').toLowerCase()
  // "tube" has long been a usual word for a cylinder: it is the curve builder only when it comes with points.
  const shape = word === 'tube' && Array.isArray(raw.points) ? 'tube' : (SCENE_SHAPE_ALIASES[word] ?? word)
  if (shape === 'chart') return 'chart'
  // `wedge` is only ever made by a pie chart: a model naming it is not a shape we know.
  return SCENE_SHAPES.includes(shape as SceneShape) || (shape !== 'chart' && shape !== 'wedge' && SCENE_TOPIC_SHAPES.includes(shape)) ? (shape as SceneShape) : null
}

type Common = Omit<SceneObject, 'shape' | 'children'>

/** The fields every solid has, checked. */
function commonOf(raw: Record<string, unknown>): Common {
  return {
    size: positive(vec3(raw.size, SCENE_DEFAULT_SIZE)),
    position: vec3(raw.position, SCENE_ORIGIN),
    rotation: vec3(raw.rotation, SCENE_ORIGIN),
    color: color(raw.color),
    spin: spin(raw.spin),
    orbit: speed(raw.orbit),
    material: material(raw.material),
    opacity: opacity(raw.opacity),
  }
}

/** The solids of a list, in order; a solid that is not drawn is counted in the budget. Nothing past the budget is read. */
function objects(list: unknown, budget: ParseBudget, depth: number): SceneObject[] {
  if (!Array.isArray(list)) return []
  const out: SceneObject[] = []
  for (const raw of list) {
    const o = object(raw, budget, depth)
    if (o) out.push(o)
  }
  return out
}

/** What a shape needs beyond the common fields, or null when it cannot be drawn (too few points, no words). */
function extras(shape: SceneShape, raw: Record<string, unknown>, common: Common, budget: ParseBudget, depth: number): SceneObject | null {
  switch (shape) {
    case 'group': return { ...common, shape, children: depth < SCENE_MAX_DEPTH ? objects(raw.objects, budget, depth + 1) : [] }
    case 'text': {
      const text = cleanText(raw.text ?? raw.label)
      if (!text || budget.labels <= 0) return null
      budget.labels--
      return { ...common, shape, text, color: typeof raw.color === 'string' ? common.color : SCENE_LABEL_COLOR }
    }
    case 'extrude': {
      const points = pointsOf(raw.points, 2, 3, SCENE_MAX_POINTS)
      return points ? { ...common, shape, points, depth: Math.max(CANVAS_MIN_SIZE, Math.abs(typeof raw.depth === 'number' && Number.isFinite(raw.depth) ? clamp(raw.depth) : 1)) } : null
    }
    case 'lathe': {
      const points = pointsOf(raw.points, 2, 2, SCENE_MAX_POINTS)
      return points ? { ...common, shape, points: points.map(([r, h]) => [Math.abs(r as number), h as number]) } : null
    }
    case 'tube': {
      const points = pointsOf(raw.points, 3, 2, SCENE_MAX_POINTS)
      return points ? { ...common, shape, points, radius: Math.max(CANVAS_MIN_SIZE, Math.abs(typeof raw.radius === 'number' && Number.isFinite(raw.radius) ? clamp(raw.radius) : 0.1)) } : null
    }
    default: return { ...common, shape }
  }
}

/** One solid: its shape, its common fields, what the shape needs, and an optional path to glide along. Null (counted) when it cannot be drawn. */
function object(raw: unknown, budget: ParseBudget, depth: number): SceneObject | null {
  const shape = isRecord(raw) ? shapeOf(raw) : null
  if (!isRecord(raw) || !shape || budget.left <= 0) {
    budget.skipped++
    return null
  }
  budget.left--
  const common = commonOf(raw)
  const built = shape === 'chart' ? expandChart(raw, common, budget) : extras(shape, raw, common, budget, depth)
  if (!built) {
    budget.skipped++
    return null
  }
  const lap = pathOf(raw.path, raw.duration)
  return lap ? { ...built, path: lap.path, duration: lap.duration } : built
}

/** Words a model uses for the list of solids when it does not write "objects". */
const LIST_KEYS = ['objects', 'shapes', 'elements', 'items', 'meshes', 'entities'] as const

/** The scene record and its list of solids: the JSON may be the bare list, or wrap the scene in a "scene" field. */
function sceneParts(data: unknown): { record: Record<string, unknown>; list: unknown[] } | null {
  if (Array.isArray(data)) return { record: {}, list: data }
  if (!isRecord(data)) return null
  for (const record of isRecord(data.scene) ? [data.scene, data] : [data]) {
    for (const key of LIST_KEYS) {
      const list = record[key]
      if (Array.isArray(list)) return { record, list }
    }
  }
  return null
}

export function parseScene(source: string): SceneResult {
  let data: unknown
  try {
    data = JSON.parse(source)
  } catch {
    return { ok: false, problem: 'The scene is not valid JSON.' }
  }
  const parts = sceneParts(data)
  if (!parts) return { ok: false, problem: 'A scene needs an "objects" list.' }
  const { record, list } = parts
  if (list.length === 0) return { ok: false, problem: 'The scene has no objects.' }
  if (list.length > SCENE_MAX_OBJECTS) return { ok: false, problem: `A scene holds at most ${SCENE_MAX_OBJECTS} objects.` }
  const budget: ParseBudget = { left: SCENE_MAX_OBJECTS, labels: SCENE_MAX_LABELS, skipped: 0 }
  const drawn = objects(list, budget, 0)
  if (drawn.length === 0) return { ok: false, problem: `Each object needs a shape: ${SCENE_SHAPES.join(', ')}.` }
  const background = typeof record.background === 'string' && SCENE_COLOR.test(record.background) ? record.background : null
  const scene: Scene = { background, camera: vec3(record.camera, SCENE_DEFAULT_CAMERA), lighting: lighting(record.lighting), ground: ground(record.ground), objects: drawn, skipped: budget.skipped }
  return { ok: true, scene }
}
