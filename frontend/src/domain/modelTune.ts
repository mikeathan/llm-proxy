import { TUNE_ABSENT, TUNE_AS_NOW, TUNE_BUSY_PERCENT, TUNE_OLD_ROWS, TUNE_SERVER_CHOICE, TUNE_SPEED_NOW, TUNE_SPEED_THEN, TUNE_SUGGESTED, TUNE_SUGGESTED_FREER, TUNE_UNDRAFTED, VALUE_LABELS } from '../constants/modelTune'
import { formatMegabytes, formatPercent, formatTokenRate } from '../utils/format/units'
import { formatArgs } from './llamaArgs'
import type { ModelTune, ModelTuneView, SpeedLine, TuneChange, TuneChoice, TuneMeasurement, TunePoint, TuneRow } from '../types/modelTune'

// What the tune of a model says, worked out for the screen: the sets of arguments it measured as rows, and the speeds by chat length.

const SECONDS_PER_MINUTE = 60

export const sameArgs = (a: readonly string[] | null | undefined, b: readonly string[] | null | undefined): boolean =>
  JSON.stringify(a ?? []) === JSON.stringify(b ?? [])

export const isActiveTune = (tune: ModelTune | null | undefined): boolean => tune?.state === 'waiting' || tune?.state === 'running'

/** One change in words: "Micro batch size: left to llama-server → 1024". */
export const changeText = ({ setting, from, to }: TuneChange): string => {
  const absent = TUNE_ABSENT[setting] ?? TUNE_SERVER_CHOICE
  return `${VALUE_LABELS[setting] ?? setting}: ${from || absent} → ${to || absent}`
}

export const spentText = (tune: ModelTune): string => `${Math.floor(tune.spent_seconds / SECONDS_PER_MINUTE)} of ${tune.limit_minutes} minutes used`

const MINUTES_PER_HOUR = 60
/** "30 minutes", "1 hour", "4 hours". */
export function limitText(minutes: number): string {
  if (minutes < MINUTES_PER_HOUR || minutes % MINUTES_PER_HOUR) return `${minutes} minutes`
  const hours = minutes / MINUTES_PER_HOUR
  return hours === 1 ? '1 hour' : `${hours} hours`
}

const PERCENT = 100
/** "about 21.4% less time"; empty when there is nothing to compare with. */
export function timeText(faster: number): string {
  return faster ? `about ${formatPercent(Math.abs(faster) * PERCENT)} ${faster > 0 ? 'less' : 'more'} time` : ''
}

/** A model file by its name alone: its folders would fill a table. */
const shortFile = (line: string): string => (/\.gguf["']?$/i.test(line) ? line.replace(/( ["']?)\/.*\//, '$1') : line)

/** What sets of arguments differ in, against the ones the model has: the lines that are new, then the ones that are gone. */
export function argsDifference(args: readonly string[], now: readonly string[]): string {
  const [mine, theirs] = [args, now].map((a) => formatArgs(a).split('\n').filter(Boolean)) as [string[], string[]]
  const added = mine.filter((line) => !theirs.includes(line))
  const flagsAdded = added.map((line) => line.split(' ')[0])
  const gone = theirs.filter((line) => !mine.includes(line) && !flagsAdded.includes(line.split(' ')[0]))
  const undrafted = gone.some((line) => line.startsWith('--spec-type '))
  const left = undrafted ? gone.filter((line) => !/^(--spec-type|-md|--model-draft|--spec-draft-model) /.test(line)) : gone
  return [...added.map(shortFile), ...left.map((line) => `without ${shortFile(line)}`), ...(undrafted ? [TUNE_UNDRAFTED] : [])].join(' · ')
}

const sum = (list: readonly number[]) => list.reduce((a, b) => a + b, 0)
const mean = (list: readonly number[]) => (list.length ? sum(list) / list.length : 0)

/** The speed over all lengths: the tokens over the time they took, so a long chat weighs as much as it lasts. */
function overall(points: readonly TunePoint[], speed: (p: TunePoint) => number, tokens: (p: TunePoint) => number): number {
  const time = sum(points.map((p) => tokens(p) / speed(p)))
  return time > 0 ? sum(points.map(tokens)) / time : 0
}

/** The mean of several measurements of the same arguments, length by length. */
const meanPoints = (runs: readonly TuneMeasurement[]): TunePoint[] =>
  (runs[0]?.points ?? []).map((p, i) => {
    const same = runs.flatMap((r) => r.points?.[i] ?? [])
    const of = (key: keyof TunePoint) => mean(same.map((x) => x[key]))
    return { prompt_tokens: p.prompt_tokens, read_per_second: of('read_per_second'), write_per_second: of('write_per_second'), seconds: of('seconds') }
  })

function meanCardFree(runs: readonly TuneMeasurement[]): number | null {
  const known = runs.flatMap((r) => r.card_free_mb ?? [])
  return known.length ? mean(known) : null
}

const suggestedTag = (view: ModelTuneView) => ((view.tune?.preset?.faster ?? 0) < 0 ? TUNE_SUGGESTED_FREER : TUNE_SUGGESTED)

function rowOf(runs: readonly TuneMeasurement[], view: ModelTuneView, key: string): TuneRow {
  const args = runs[0]!.args ?? []
  const outdated = runs[0]!.outdated
  const suggested = !outdated && !!view.tune?.preset && sameArgs(args, view.tune.preset.args)
  const ran = runs.filter((r) => r.points?.length)
  const points = meanPoints(ran)
  return {
    key,
    label: sameArgs(args, view.args) ? TUNE_AS_NOW : argsDifference(args, view.args),
    current: !outdated && sameArgs(args, view.args),
    suggested,
    tag: suggested ? suggestedTag(view) : '',
    outdated,
    read: overall(points, (p) => p.read_per_second, (p) => p.prompt_tokens),
    write: overall(points, (p) => p.write_per_second, () => 1),
    memoryMb: mean(ran.map((r) => r.memory_mb ?? 0).filter(Boolean)),
    cardFreeMb: meanCardFree(ran),
    points,
    failure: ran.length ? '' : (runs[0]!.failure ?? ''),
  }
}

/** One row for each set of arguments: what the model has now first, then the others in the order they were tried, the out-of-date ones last. */
export function tuneRows(view: ModelTuneView): TuneRow[] {
  const groups = new Map<string, TuneMeasurement[]>()
  for (const m of view.measurements) {
    const key = JSON.stringify([m.outdated, m.args ?? [], m.lengths])
    groups.set(key, [...(groups.get(key) ?? []), m])
  }
  const rows = [...groups].map(([key, runs]) => rowOf(runs, view, key))
  const old = rows.filter((r) => r.outdated && !r.failure).slice(-TUNE_OLD_ROWS)
  return [...rows.filter((r) => r.current), ...rows.filter((r) => !r.current && !r.outdated), ...old]
}

/** The lines of a chart of speed by chat length: the arguments the model has and the suggested ones, when they answered the same questions. */
export function speedLines(rows: readonly TuneRow[], speed: 'read_per_second' | 'write_per_second'): { lengths: number[]; lines: SpeedLine[] } {
  const current = rows.find((r) => r.current && r.points.length)
  const suggested = rows.find((r) => r.suggested && !r.current && r.points.length)
  const lengths = (current ?? suggested)?.points.map((p) => p.prompt_tokens) ?? []
  const lines = [current, suggested].flatMap((r) =>
    r && r.points.length === lengths.length ? [{ label: r === suggested ? r.tag : TUNE_AS_NOW, suggested: r === suggested, values: r.points.map((p) => p[speed]) }] : [],
  )
  return { lengths, lines }
}

/** The tune was of another model file, computer, llama.cpp build or environment than there is now. */
export const isOutdatedTune = (view: ModelTuneView): boolean => view.measurements.length > 0 && view.measurements.every((m) => m.outdated)

/** What is left free on the card now and with the suggested arguments; empty when either is not known. */
export function cardFreeText(view: ModelTuneView): string {
  const rows = tuneRows(view)
  const now = rows.find((r) => r.current)?.cardFreeMb ?? null
  const then = rows.find((r) => r.suggested)?.cardFreeMb ?? null
  return now === null || then === null ? '' : `Left free on the graphics card: ${formatMegabytes(now)} now, ${formatMegabytes(then)} with these.`
}

const ranRow = (view: ModelTuneView, which: (r: TuneRow) => boolean) => tuneRows(view).find((r) => which(r) && r.points.length)

/** The speed the model has now; empty until it is measured. */
export function speedNowText(view: ModelTuneView): string {
  const now = ranRow(view, (r) => r.current)
  return now ? TUNE_SPEED_NOW(formatTokenRate(now.write), formatTokenRate(now.read)) : ''
}

/** The speed now and with the suggested arguments; empty when either is not known. */
export function speedThenText(view: ModelTuneView): string {
  const now = ranRow(view, (r) => r.current)
  const then = ranRow(view, (r) => r.suggested && !r.current)
  return now && then ? TUNE_SPEED_THEN([formatTokenRate(now.write), formatTokenRate(then.write)], [formatTokenRate(now.read), formatTokenRate(then.read)]) : ''
}

/** How busy other programs were at most just before a measurement that still counts, when that makes the comparison doubtful; else 0. */
export function busiest(view: ModelTuneView): number {
  const most = Math.max(0, ...view.measurements.filter((m) => !m.outdated).map((m) => m.busy_percent ?? 0))
  return most >= TUNE_BUSY_PERCENT ? most : 0
}

/** The options whose answers were checked, numbered, with the fastest one's speed as 100. */
export function tuneChoices(view: ModelTuneView): TuneChoice[] {
  const checked = (view.tune?.options ?? []).filter((o) => o.asked > 0)
  const fastest = Math.min(...checked.map((o) => o.seconds))
  return checked.map((option, i) => {
    const current = sameArgs(option.args, view.args)
    return {
      number: i + 1, current, option,
      label: current ? TUNE_AS_NOW : argsDifference(option.args, view.args),
      right: (option.passed / option.asked) * PERCENT,
      speed: (fastest / option.seconds) * PERCENT,
    }
  })
}

/** Choices drawn at one place: two dots on top of each other would read as one. */
export function choicesByPlace(choices: readonly TuneChoice[]): TuneChoice[][] {
  const places = new Map<string, TuneChoice[]>()
  for (const c of choices) {
    const key = `${Math.round(c.speed)}:${Math.round(c.right)}`
    places.set(key, [...(places.get(key) ?? []), c])
  }
  return [...places.values()]
}
