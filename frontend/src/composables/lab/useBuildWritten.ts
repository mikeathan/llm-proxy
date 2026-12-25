import { ref, watch } from 'vue'
import { LabService } from '../../services/lab/labService'
import type { ScriptBuildView } from '../../types/agentHousekeeping'

/**
 * The code a running build has written so far. The server holds it while the build runs, so a page that is opened again shows all of it and goes on from
 * there; each read brings only what is new. It is read when a poll brings news of the build, and has no timer of its own.
 */
export function useBuildWritten(experiment: () => string, build: () => ScriptBuildView | undefined) {
  const text = ref('')
  let held = { of: '', reply: 0, next: 0 }
  let reading = false

  async function read(id: string, of: string): Promise<void> {
    if (held.of !== of) {
      held = { of, reply: 0, next: 0 }
      text.value = ''
    }
    if (reading) return
    reading = true
    try {
      const said = await LabService.written(id, held.reply, held.next)
      if (held.of !== of) return // another build is shown by now
      text.value = said.from > 0 ? text.value + said.text : said.text
      held = { of, reply: said.reply, next: said.next }
    } catch {
      // The next poll asks again, and the board says when the server cannot be reached.
    } finally {
      reading = false
    }
  }

  watch(build, (now) => { if (now) void read(experiment(), now.id) }, { immediate: true })
  return { text }
}
