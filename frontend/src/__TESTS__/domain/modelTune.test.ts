import { describe, expect, it } from 'vitest'
import { argsDifference, changeText, choicesByPlace, isOutdatedTune, limitText, speedLines, tuneChoices, tuneRows } from '../../domain/modelTune'
import type { ModelTuneView, TuneMeasurement } from '../../types/modelTune'

const NOW = ['-c', '16384', '-ngl', '20']
const BETTER = ['-c', '16384', '--ubatch-size', '1024']
const run = (args: string[], read: number, extra: Partial<TuneMeasurement> = {}): TuneMeasurement => ({
  args, lengths: [500, 1500], at: '2026-12-24T09:00:00Z', memory_mb: 1000, outdated: false,
  points: [
    { prompt_tokens: 500, read_per_second: read, write_per_second: 10, seconds: 1 },
    { prompt_tokens: 1500, read_per_second: read / 2, write_per_second: 5, seconds: 2 },
  ],
  ...extra,
})
const view = (measurements: TuneMeasurement[]): ModelTuneView => ({
  args: NOW, measurements, quick_limit_minutes: 10, default_limit_minutes: 30, min_limit_minutes: 5, max_limit_minutes: 240, default_keep_free_mb: 1024,
  tune: { kind: 'quick', state: 'done', started_at: '', limit_minutes: 30, keep_free_mb: 0, spent_seconds: 0, base_args: NOW, preset: { args: BETTER, changes: [], faster: 0.2 } },
})

describe('tuneRows', () => {
  it('puts the arguments of now first as the mean of their runs, names the suggested ones, and keeps what is out of date last and marked', () => {
    const rows = tuneRows(view([run(NOW, 50, { outdated: true }), run(BETTER, 200), run(NOW, 90), run(NOW, 110)]))
    expect(rows.map((r) => [r.label, r.current, r.suggested, r.outdated])).toEqual([
      ['As set now', true, false, false],
      ['--ubatch-size 1024 · without -ngl 20', false, true, false],
      ['As set now', false, false, true],
    ])
    // 500 tokens at 100 and 1500 at 50 a second are 2000 in 35 s.
    expect(rows[0]!.read).toBeCloseTo(2000 / 35)
    expect(rows[0]!.write).toBeCloseTo(2 / (1 / 10 + 1 / 5))
  })
  it('keeps why arguments did not run', () => {
    expect(tuneRows(view([run(BETTER, 0, { points: undefined, failure: 'It needs about 40 GB' })]))[0]).toMatchObject({ failure: 'It needs about 40 GB', read: 0, points: [] })
  })
})

describe('speedLines', () => {
  it('compares now with the suggested by length', () => {
    expect(speedLines(tuneRows(view([run(NOW, 100), run(BETTER, 200)])), 'read_per_second')).toEqual({
      lengths: [500, 1500],
      lines: [{ label: 'As set now', suggested: false, values: [100, 50] }, { label: 'Faster', suggested: true, values: [200, 100] }],
    })
  })
  it('never draws a line of what is out of date', () => {
    expect(speedLines(tuneRows(view([run(NOW, 100, { outdated: true })])), 'read_per_second').lines).toEqual([])
  })
})

describe('words', () => {
  it('a changed value is one difference, not two', () => expect(argsDifference(['-ngl', '40'], ['-ngl', '20'])).toBe('-ngl 40'))
  it('says that nothing is drafted, without the file that is then not used', () =>
    expect(argsDifference(['-t', '8'], ['-t', '8', '--spec-type', 'draft-mtp', '--model-draft', '/models/a/mtp-q.gguf'])).toBe('without drafting ahead'))
  it('names a file without its folders', () => {
    expect(argsDifference(['--model-draft', '/models/a/mtp-q.gguf'], [])).toBe('--model-draft mtp-q.gguf')
    expect(argsDifference([], ['--mmproj', '/models/a/eye.gguf'])).toBe('without --mmproj eye.gguf')
  })
  it('names what is left to llama-server', () => expect(changeText({ setting: 'micro_batch', from: '', to: '1024' })).toBe('Micro batch size: left to llama-server → 1024'))
  it('says that drafting is off, which llama-server does not decide', () =>
    expect(changeText({ setting: 'drafting', from: 'draft-mtp', to: '' })).toBe('Drafting ahead: draft-mtp → off'))
})

describe('tuneChoices', () => {
  const option = (args: string[], seconds: number, passed: number, asked = 30) => ({ args, changes: null, seconds, faster: 0, passed, asked })
  const of = (...options: ReturnType<typeof option>[]): ModelTuneView => ({ ...view([]), tune: { ...view([]).tune!, options } })

  it('takes the fastest as 100 and leaves out what was not checked', () => {
    const list = tuneChoices(of(option(NOW, 100, 27), option(BETTER, 50, 24), option(['-x'], 10, 0, 0)))
    expect(list.map((c) => [c.number, c.current, c.speed, c.right])).toEqual([[1, true, 50, 90], [2, false, 100, 80]])
  })
  it('draws two at one place as one dot with both numbers', () => {
    const places = choicesByPlace(tuneChoices(of(option(NOW, 100, 27), option(BETTER, 100, 27), option(['-x'], 100, 12))))
    expect(places.map((p) => p.map((c) => c.number))).toEqual([[1, 2], [3]])
  })
  it('has nothing to show without a tune', () => expect(tuneChoices({ ...view([]), tune: null })).toEqual([]))
  it('knows a tune of an older build', () => {
    expect(isOutdatedTune(view([run(NOW, 1, { outdated: true })]))).toBe(true)
    expect(isOutdatedTune(view([run(NOW, 1, { outdated: true }), run(NOW, 1)]))).toBe(false)
  })
})

it('says a limit in minutes or hours', () => expect([15, 60, 90, 240].map(limitText)).toEqual(['15 minutes', '1 hour', '90 minutes', '4 hours']))
