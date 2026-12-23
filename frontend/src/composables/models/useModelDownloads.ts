import { computed, onMounted, ref } from 'vue'
import { ModelHubService } from '../../services/modelHubService'
import { asSentence, downloadTitle, isUnfinished } from '../../domain/modelHub'
import { errorMessage } from '../../utils/errors'
import { usePolling } from '../ui/usePolling'
import { useToast } from '../useToast'
import { useModels } from './useModels'
import type { DownloadedModelFile, ModelDownload } from '../../types/modelHub'

const POLL_MS = 1000
const READ_FAILED = 'The server did not answer.'

// One list for the whole app: Find models and This computer show the same downloads, which go on in the server without a page.
const downloads = ref<ModelDownload[]>([])
const error = ref('')
const busyIds = ref<ReadonlySet<string>>(new Set())
let inFlight = false
// Counts the changes made here, so that a list read before one does not undo it on the screen.
let epoch = 0

/** Takes a new list; a download that has just finished is said once, and its file is then in the model folder. */
function apply(next: ModelDownload[]) {
  const finished = next.filter((d) => d.state === 'done' && downloads.value.some((was) => was.id === d.id && isUnfinished(was)))
  downloads.value = next
  if (!finished.length) return
  for (const d of finished) useToast().success(`${downloadTitle(d)} is downloaded`)
  void useModels().refresh()
}

async function load(): Promise<void> {
  if (inFlight) return
  inFlight = true
  const mine = epoch
  try {
    const next = await ModelHubService.downloads()
    if (mine === epoch) apply(next)
    error.value = ''
  } catch (e) {
    error.value = asSentence(errorMessage(e, READ_FAILED))
  } finally {
    inFlight = false
  }
}

/** The list with this download in its place, or at the end when it is new. */
const withOne = (list: readonly ModelDownload[], one: ModelDownload): ModelDownload[] =>
  list.some((d) => d.id === one.id) ? list.map((d) => (d.id === one.id ? one : d)) : [...list, one]

/** Runs one change of a download; its buttons wait meanwhile. False when it was refused, which is said in a notice. */
async function change(key: string, call: () => Promise<ModelDownload | ModelDownload[]>): Promise<boolean> {
  busyIds.value = new Set([...busyIds.value, key])
  try {
    const result = await call()
    epoch++
    apply(Array.isArray(result) ? result : withOne(downloads.value, result))
    return true
  } catch (e) {
    useToast().error(asSentence(errorMessage(e)))
    return false
  } finally {
    busyIds.value = new Set([...busyIds.value].filter((id) => id !== key))
  }
}

/** The busy key of a change to every download at once. */
export const ALL = 'all'

/** What a choice of a model is called while its download is being asked for, before it has an id. */
export const choiceKey = (repo: string, choice: string): string => `${repo}/${choice}`

/** The model downloads as a screen sees them. Call it in a component's setup; the list is read again every second while one is on its way. */
export function useModelDownloads() {
  onMounted(() => void load())
  usePolling(() => {
    if (downloads.value.some(isUnfinished)) void load()
  }, POLL_MS)
  return {
    downloads,
    error,
    busyIds,
    unfinished: computed(() => downloads.value.filter(isUnfinished).length),
    refresh: load,
    start: (repo: string, choice: string) => change(choiceKey(repo, choice), () => ModelHubService.start(repo, choice)),
    pause: (id: string) => change(id, () => ModelHubService.pause(id)),
    resume: (id: string) => change(id, () => ModelHubService.resume(id)),
    pauseAll: () => change(ALL, () => ModelHubService.pauseAll()),
    resumeAll: () => change(ALL, () => ModelHubService.resumeAll()),
    clearFinished: () => change(ALL, () => ModelHubService.clearFinished()),
    deleteFile: async (id: string) => {
      const done = await change(id, () => ModelHubService.deleteFile(id))
      if (done) void useModels().refresh() // the file was offered as one to add
      return done
    },
    remove: (id: string) => change(id, () => ModelHubService.remove(id)),
    /** The finished file, ready for the model editor; null when it could not be read, which is said in a notice. */
    fileOf: async (id: string): Promise<DownloadedModelFile | null> => {
      try {
        return await ModelHubService.file(id)
      } catch (e) {
        useToast().error(asSentence(errorMessage(e)))
        return null
      }
    },
  }
}
