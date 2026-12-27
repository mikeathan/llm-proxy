import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref, type EffectScope } from 'vue'
import { useBuildProgress } from '../../../composables/lab/useBuildProgress'
import type { ScriptBuildView } from '../../../types/agentHousekeeping'

const POLL = 2000
const view = (more: Partial<ScriptBuildView> = {}): ScriptBuildView => ({ id: 'b1', state: 'building', request: 'r', stage: 'thinking', tokens: 0, try: 1, elapsed_seconds: 0, ...more })

describe('useBuildProgress', () => {
  const build = ref<ScriptBuildView>()
  let scope: EffectScope
  let progress: ReturnType<typeof useBuildProgress>
  const start = (first?: ScriptBuildView) => {
    build.value = first
    scope = effectScope()
    progress = scope.run(() => useBuildProgress(() => build.value))!
  }
  const poll = async (more: Partial<ScriptBuildView>, after = POLL) => {
    vi.advanceTimersByTime(after)
    build.value = view(more)
    await nextTick()
  }
  beforeEach(() => { vi.useFakeTimers() })
  afterEach(() => { scope.stop(); vi.useRealTimers() })

  it('measures the speed between two answers, never from a page opened half-way', async () => {
    start(view({ tokens: 263_000, elapsed_seconds: 650 }))
    expect(progress.speeds.value).toEqual([])
    expect(progress.speed.value).toBeNull()
    await poll({ tokens: 263_800 })
    expect(progress.speeds.value).toEqual([400])
    expect(progress.speed.value).toBe(400)
  })

  it('takes the time that really passed, so a tab that was hidden shows no spike', async () => {
    start(view({ tokens: 1000 }))
    await poll({ tokens: 25_000 }, 60_000)
    expect(progress.speeds.value).toEqual([400])
  })

  it('waits for the next answer when two come at once', async () => {
    start(view({ tokens: 1000 }))
    await poll({ tokens: 1100 }, 100)
    expect(progress.speeds.value).toEqual([])
    await poll({ tokens: 1800 }, 1900)
    expect(progress.speeds.value).toEqual([400])
  })

  it('counts anew in each stage and each try, never backwards', async () => {
    start(view({ tokens: 9000 }))
    await poll({ stage: 'writing', tokens: 200 })
    await poll({ stage: 'writing', tokens: 1000 })
    await poll({ stage: 'writing', tokens: 100, try: 2 })
    expect(progress.speeds.value).toEqual([400])
  })

  it('falls to nothing when nothing comes, and says so after a while', async () => {
    start(view({ tokens: 1000 }))
    for (let i = 0; i < 5; i++) await poll({ tokens: 1000, idle_seconds: 89 })
    expect(progress.speed.value).toBe(0)
    expect(progress.quiet.value).toBe(false)
    await poll({ tokens: 1000, idle_seconds: 90 })
    expect(progress.quiet.value).toBe(true)
    await poll({ state: 'waiting', stage: 'waiting', idle_seconds: 300 })
    expect(progress.quiet.value).toBe(false)
  })

  it('keeps a bounded number of speeds', async () => {
    start(view())
    for (let i = 1; i <= 100; i++) await poll({ tokens: i * 800 })
    expect(progress.speeds.value).toHaveLength(40)
  })

  it('logs each step once, with when it was reached, and starts again for another build', async () => {
    start(view({ stage: 'asking', elapsed_seconds: 1 }))
    await poll({ stage: 'thinking', tokens: 10, elapsed_seconds: 3 })
    await poll({ stage: 'thinking', tokens: 900, elapsed_seconds: 5 })
    await poll({ stage: 'writing', tokens: 10, elapsed_seconds: 60 })
    expect(progress.steps.value.map((s) => [s.stage, s.at])).toEqual([['asking', 1], ['thinking', 3], ['writing', 60]])
    await poll({ id: 'b2', stage: 'asking', elapsed_seconds: 0 })
    expect(progress.steps.value.map((s) => s.stage)).toEqual(['asking'])
    expect(progress.speeds.value).toEqual([])
  })

  it('has nothing to say before the build is known', () => {
    start()
    expect(progress.steps.value).toEqual([])
    expect(progress.quiet.value).toBe(false)
  })
})
