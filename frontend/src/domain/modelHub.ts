import { PRODUCT_NAME } from '../config/brand'
import type { HubChoice, HubModel, ModelDownload, ModelDownloadState, ModelFit, ModelFolder, ModelMemory, ModelQuality } from '../types/modelHub'
import type { StatusState } from '../types/ui'
import { formatBytes, formatParameters } from '../utils/format/formatters'
import { formatElapsedSeconds } from '../utils/format/time'
import { formatTokenCount } from '../utils/format/units'

// The words of Models · Find models: what a file's quality and fit mean to a person, and how a download is doing.

export const QUALITY_WORDS: Record<ModelQuality, string> = {
  low: 'Poor answers',
  fair: 'Reduced quality',
  good: 'Good quality',
  high: 'Very good quality',
  full: 'Original quality',
}

/** Whether a file of this size runs here. On a computer without a graphics card there is only one way to run it, so "slower" says nothing. */
export function fitTag(fit: ModelFit | undefined, memory: ModelMemory | undefined): { state: StatusState; label: string } | null {
  if (fit === 'gpu') return { state: 'success', label: 'Fits the GPU' }
  if (fit === 'too_big') return { state: 'error', label: 'Too big' }
  if (fit === 'shared') return memory && memory.gpu_bytes > 0 ? { state: 'info', label: 'Fits, slower' } : { state: 'success', label: 'Fits' }
  return null
}

/** What the fit is judged against. */
export function memoryWords(memory: ModelMemory | undefined): string {
  if (!memory?.shared_bytes) return ''
  if (!memory.gpu_bytes) return `This computer can run models up to about ${formatBytes(memory.shared_bytes)}.`
  return `Judged for this computer: ${formatBytes(memory.gpu_bytes)} of graphics memory, ${formatBytes(memory.shared_bytes)} together with the main memory.`
}

export const ownerOf = (id: string): string => id.slice(0, id.indexOf('/'))
/** The model's name without the "-GGUF" most repositories end in: every model listed here is one. */
export const nameOf = (id: string): string => id.slice(id.indexOf('/') + 1).replace(/[-_.]gguf$/i, '')

// What a publisher adds to a model's name for one way of packing it: "-qat", "-q4_0", "-Q4_K_M", "-bf16".
const PACKING = /(?:[-_.](?:gguf|qat|i?q\d\w*|b?f(?:16|32)))+$/i
/** What to search for to find other publishers' copies of the same model. */
export const copiesOf = (id: string): string => id.slice(id.indexOf('/') + 1).replace(PACKING, '')

/** The size and window of a model in a few words: "8.2B parameters · 41.0K context". */
export const modelFacts = (m: Pick<HubModel, 'parameters' | 'context_length'>): string =>
  [m.parameters ? `${formatParameters(m.parameters)} parameters` : '', m.context_length ? `${formatTokenCount(m.context_length)} context` : ''].filter(Boolean).join(' · ')

// What a publisher may say a model does that a chat can use. Many say nothing, which is no reason to warn.
const CHAT_TASKS: readonly string[] = ['text-generation', 'image-text-to-text', 'any-to-any', 'conversational', 'text2text-generation', 'video-text-to-text', 'audio-text-to-text']

/** What the model is for, when it is not for chatting ("text to image"); '' when it is, or when nothing is said. */
export const otherTask = (task: string | undefined): string => (task && !CHAT_TASKS.includes(task) ? task.replace(/-/g, ' ') : '')

const BUSY: readonly ModelDownloadState[] = ['queued', 'running', 'checking']
export const isUnfinished = (d: Pick<ModelDownload, 'state'>): boolean => BUSY.includes(d.state)

export const canResume = (d: Pick<ModelDownload, 'state'>): boolean => d.state === 'stopped' || d.state === 'failed'

export const downloadPercent = (d: Pick<ModelDownload, 'held_bytes' | 'size_bytes'>): number =>
  d.size_bytes > 0 ? Math.min(100, Math.floor((d.held_bytes / d.size_bytes) * 100)) : 0

/** How a download is doing, in one line. */
export function downloadWords(d: ModelDownload): string {
  const amount = `${formatBytes(d.held_bytes)} of ${formatBytes(d.size_bytes)}`
  if (d.state === 'done') return `${formatBytes(d.size_bytes)} · checked`
  if (d.state === 'queued') return `Waiting · ${amount}`
  if (d.state === 'checking') return `Checking what has arrived · ${amount}`
  if (d.state === 'stopped') return `Paused · ${amount}`
  if (d.state === 'failed') return `Stopped · ${amount}`
  if (!d.bytes_per_second) return amount
  const left = formatElapsedSeconds((d.size_bytes - d.held_bytes) / d.bytes_per_second)
  return `${amount} · ${formatBytes(d.bytes_per_second)}/s · ${left} left`
}

/** The download of a choice, when the list has one. Its path ends in the repository's name and the choice's first file. */
export const downloadOf = (list: readonly ModelDownload[], repo: string, choice: Pick<HubChoice, 'id'>): ModelDownload | undefined =>
  list.find((d) => d.repo === repo && d.path.endsWith(`/${repo}/${choice.id}`))

export const downloadTitle = (d: Pick<ModelDownload, 'repo' | 'label'>): string => `${nameOf(d.repo)} · ${d.label}`

/** The repositories whose files are in the model folder, read from where the downloads are saved: …/owner/name/file. */
export const isHere = (paths: readonly string[], repo: string): boolean => paths.some((p) => p.includes(`/${repo}/`))

/** What stops a download from being saved, and what to do about it; null when the folder is ready. */
export function folderProblem(folder: ModelFolder | undefined, account: string | undefined): { title: string; body: string; command?: string } | null {
  const who = account ? `The service runs as “${account}”, which` : 'The service'
  switch (folder?.state) {
    case 'unset':
      return { title: 'Choose a model folder first', body: 'Downloads are saved in the model folder, and none is set yet.' }
    case 'missing':
      return { title: 'The model folder does not exist', body: `Create ${folder.path}, or choose another folder.` }
    case 'read_only':
    case 'denied':
      return {
        title: 'Downloads need access to your model folder',
        body: `${who} may read ${folder.path} but not save files there. You can look around now; to download, run this in the ${PRODUCT_NAME} folder on that computer and answer yes to saving models and to the restart:`,
        command: 'sudo ./setup.sh access',
      }
  }
  return null
}

/** The server's refusals start in lower case, as Go errors do; on a page they are sentences. */
export const asSentence = (text: string): string => {
  const t = text.trim()
  return t ? `${t[0]!.toUpperCase()}${t.slice(1)}${/[.!?]$/.test(t) ? '' : '.'}` : t
}
