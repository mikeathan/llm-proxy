import { AdminApiService } from '../../services/admin/adminService'
import { useToast } from '../useToast'
import { errorMessage } from '../../utils/errors'
import { waitForRestart } from '../../utils/system/waitForRestart'

// The backend finishes its work, stops and comes back; the page reloads once the new process answers
// (utils/system/waitForRestart), not at a fixed time that a slow shutdown could outlast.
const RESTART_WAIT = { intervalMs: 1000, downWaitMs: 20_000, timeoutMs: 90_000 } as const
const RESTART_WAITING = 'Restarting… the page reloads when the backend is back.'
const RESTART_TIMED_OUT = 'The backend has not come back after 90 seconds. Check the service on the host, then reload this page.'
const RESTART_FAILED = 'Could not restart the backend'

/** Restarts the backend and reloads the page when it is back: Settings' Restart button and a restore share it. */
export function useRestartBackend() {
  const toast = useToast()

  /** False when the restart could not be asked for; otherwise the page reloads (or says it waited too long). */
  async function restartAndReload(): Promise<boolean> {
    try {
      await AdminApiService.restartSystem()
      toast.info(RESTART_WAITING)
    } catch (e) {
      toast.error(`${RESTART_FAILED}: ${errorMessage(e)}`)
      return false
    }
    const result = await waitForRestart({
      probe: AdminApiService.probeHealth,
      sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
      now: Date.now,
      ...RESTART_WAIT,
    })
    if (result === 'back') window.location.reload()
    else toast.error(RESTART_TIMED_OUT)
    return true
  }

  return { restartAndReload }
}
