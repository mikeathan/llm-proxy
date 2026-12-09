// After Restart, the old process finishes its work and stops (up to its shutdown timeout), then the supervisor starts
// a new one. Reloading at a fixed time could land while nothing answers. This waits for the old process to stop
// answering, then for an answer from the new one. A restart quicker than one poll is never seen going down, so once
// the wait for that runs out, any answer counts.

import type { RestartWait, RestartWaitOptions } from '../../types/admin'

export async function waitForRestart({ probe, sleep, now, intervalMs, downWaitMs, timeoutMs }: RestartWaitOptions): Promise<RestartWait> {
  const start = now()
  let wentDown = false
  while (now() - start < timeoutMs) {
    await sleep(intervalMs)
    const up = await probe()
    if (!up) wentDown = true
    else if (wentDown || now() - start >= downWaitMs) return 'back'
  }
  return 'timeout'
}
