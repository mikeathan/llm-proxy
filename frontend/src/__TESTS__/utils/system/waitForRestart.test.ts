import { describe, expect, it } from 'vitest'
import { waitForRestart } from '../../../utils/system/waitForRestart'

// A fake clock: sleep moves time on, so a test never waits for real.
function clock() {
  let t = 0
  return { now: () => t, sleep: async (ms: number) => { t += ms } }
}

// The probe answers in turn from a script; once the script is used up it repeats the last answer.
function scripted(answers: boolean[]) {
  let i = 0
  return async () => answers[Math.min(i++, answers.length - 1)] ?? false
}

describe('waitForRestart', () => {
  it('waits for the old process to go and the new one to answer', async () => {
    const c = clock()
    const result = await waitForRestart({ probe: scripted([true, true, false, false, true]), ...c, intervalMs: 1000, downWaitMs: 20_000, timeoutMs: 60_000 })
    expect(result).toBe('back')
    expect(c.now()).toBeGreaterThanOrEqual(4000)
  })

  // A restart faster than one poll is never seen going down: once the wait for it runs out, an answer counts.
  it('accepts an answer when the restart was too quick to see', async () => {
    const c = clock()
    expect(await waitForRestart({ probe: scripted([true]), ...c, intervalMs: 1000, downWaitMs: 5000, timeoutMs: 60_000 })).toBe('back')
    expect(c.now()).toBeGreaterThanOrEqual(5000)
  })

  it('gives up when the backend does not come back', async () => {
    const c = clock()
    expect(await waitForRestart({ probe: scripted([false]), ...c, intervalMs: 1000, downWaitMs: 5000, timeoutMs: 30_000 })).toBe('timeout')
    expect(c.now()).toBeGreaterThanOrEqual(30_000)
  })
})
