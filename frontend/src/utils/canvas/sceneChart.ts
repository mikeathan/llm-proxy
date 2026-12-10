import { SCENE_CHART_COLORS, SCENE_MAX_LABELS, SCENE_MAX_VALUES } from '../../constants/canvas'
import type { ParseBudget, SceneObject, Vec3 } from '../../types/canvas'
import { cleanText } from './sceneExtras'

// A chart is a macro: at parse time it becomes a group of boxes, a tube with markers, or wedges, plus labels. The renderer never learns what a chart
// is, and every part counts against the scene's one budget of solids, so a chart cannot get round the limits.

type Common = Omit<SceneObject, 'shape' | 'children'>

const TINY = 1e-9
const LABEL_HEIGHT = 0.3

/** The part, if the scene may still hold one. */
function take(budget: ParseBudget, part: SceneObject, children: SceneObject[]): void {
  if (budget.left <= 0) return
  budget.left--
  children.push(part)
}

const part = (common: Common, over: Partial<SceneObject> & Pick<SceneObject, 'shape'>): SceneObject =>
  ({ ...common, position: [0, 0, 0], rotation: [0, 0, 0], spin: [0, 0, 0], orbit: 0, ...over }) as SceneObject

function label(budget: ParseBudget, common: Common, children: SceneObject[], text: string | undefined, at: Vec3, height: number): void {
  const words = cleanText(text)
  if (!words || budget.labels <= 0 || budget.left <= 0) return
  budget.labels--
  take(budget, part(common, { shape: 'text', text: words, size: [height, height, height], position: at, color: '#ffffff', material: 'matte', opacity: 1 }), children)
}

const colorOf = (named: boolean, common: Common, i: number): string => (named ? common.color : (SCENE_CHART_COLORS[i % SCENE_CHART_COLORS.length] as string))

function bars(values: number[], labels: string[], common: Common, named: boolean, budget: ParseBudget): SceneObject[] {
  const [w, h, d] = common.size
  const top = Math.max(...values, TINY)
  const slot = w / values.length
  const out: SceneObject[] = []
  values.forEach((v, i) => {
    const height = Math.max((v / top) * h, 0.02)
    const x = -w / 2 + slot * (i + 0.5)
    take(budget, part(common, { shape: 'box', size: [slot * 0.7, height, d], position: [x, height / 2, 0], color: colorOf(named, common, i) }), out)
    label(budget, common, out, labels[i], [x, -LABEL_HEIGHT, d / 2], Math.min(LABEL_HEIGHT, slot * 0.5))
  })
  return out
}

function line(values: number[], labels: string[], common: Common, named: boolean, budget: ParseBudget): SceneObject[] {
  const [w, h] = common.size
  const top = Math.max(...values, TINY)
  const at = (i: number): [number, number, number] => [-w / 2 + (values.length === 1 ? w / 2 : (w * i) / (values.length - 1)), (values[i] as number / top) * h, 0]
  const out: SceneObject[] = []
  const color = colorOf(named, common, 0)
  if (values.length >= 2) take(budget, part(common, { shape: 'tube', points: values.map((_, i) => at(i)), radius: Math.max(h * 0.025, 0.02), color }), out)
  values.forEach((_, i) => {
    take(budget, part(common, { shape: 'sphere', size: [h * 0.09, h * 0.09, h * 0.09], position: at(i), color: colorOf(named, common, i + 1) }), out)
    label(budget, common, out, labels[i], [at(i)[0], -LABEL_HEIGHT, 0], LABEL_HEIGHT)
  })
  return out
}

function pie(values: number[], labels: string[], common: Common, named: boolean, budget: ParseBudget): SceneObject[] {
  const [w, h] = common.size
  const total = values.reduce((a, b) => a + b, 0)
  if (total <= TINY) return []
  const thick = Math.max(h * 0.15, 0.1)
  const out: SceneObject[] = []
  let start = 0
  values.forEach((v, i) => {
    const length = (v / total) * Math.PI * 2
    if (length > 1e-6) take(budget, part(common, { shape: 'wedge', size: [w, thick, w], position: [0, thick / 2, 0], arc: [start, length], color: colorOf(named, common, i) }), out)
    const mid = start + length / 2
    label(budget, common, out, labels[i], [Math.sin(mid) * w * 0.62, thick + 0.1, Math.cos(mid) * w * 0.62], LABEL_HEIGHT)
    start += length
  })
  return out
}

const KINDS = { bar: bars, line, pie } as const

/** A chart as a group: kind `bar`, `line` or `pie`, up to SCENE_MAX_VALUES values (negatives and non-numbers are left out), labels by position. Null when it has no value to draw. */
export function expandChart(raw: Record<string, unknown>, common: Common, budget: ParseBudget): SceneObject | null {
  const kind = typeof raw.kind === 'string' && Object.prototype.hasOwnProperty.call(KINDS, raw.kind.toLowerCase()) ? (raw.kind.toLowerCase() as keyof typeof KINDS) : 'bar'
  const values = (Array.isArray(raw.values) ? raw.values : [])
    .filter((v): v is number => typeof v === 'number' && Number.isFinite(v))
    .slice(0, SCENE_MAX_VALUES)
    .map((v) => Math.abs(v))
  if (values.length === 0) return null
  const labels = (Array.isArray(raw.labels) ? raw.labels : []).slice(0, SCENE_MAX_LABELS).map((l) => String(cleanText(l) ?? ''))
  const children = KINDS[kind](values, labels, common, typeof raw.color === 'string', budget)
  return children.length === 0 ? null : ({ ...common, shape: 'group', children } as SceneObject)
}
