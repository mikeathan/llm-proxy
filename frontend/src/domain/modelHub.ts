import { PRODUCT_NAME } from '../config/brand'
import { HUB_KINDS, HUB_SIZES } from '../types/modelHub'
import type { HubChoice, HubKind, HubModel, HubSize, ModelDownload, ModelDownloadState, ModelFit, ModelFolder, ModelHubOverview, ModelMemory, ModelQuality } from '../types/modelHub'
import type { ChoiceOption, Fact, FactTone, StatusState } from '../types/ui'
import { formatBytes, formatParameters } from '../utils/format/formatters'
import { formatElapsedSeconds } from '../utils/format/time'
import { formatShortCount } from '../utils/format/units'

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

export const ownerOf = (id: string): string => id.slice(0, id.indexOf('/'))
/** The model's name without the "-GGUF" most repositories end in: every model listed here is one. */
export const nameOf = (id: string): string => id.slice(id.indexOf('/') + 1).replace(/[-_.]gguf$/i, '')

// What a publisher adds to a model's name for one way of packing it: "-qat", "-q4_0", "-Q4_K_M", "-bf16".
const PACKING = /(?:[-_.](?:gguf|qat|i?q\d\w*|b?f(?:16|32)))+$/i
/** What to search for to find other publishers' copies of the same model. */
export const copiesOf = (id: string): string => id.slice(id.indexOf('/') + 1).replace(PACKING, '')

export const KIND_LABELS: Record<HubKind, string> = {
  chat: 'Chat',
  vision: 'Reads images',
  transcribe: 'Speech to text',
  speak: 'Text to speech',
  image: 'Makes images',
  video: 'Makes video',
  embed: 'Search & embeddings',
}
const KIND_ICONS: Record<HubKind, string> = { chat: 'chat', vision: 'camera', transcribe: 'message', speak: 'speaker', image: 'edit', video: 'tv', embed: 'search' }

export const isHubKind = (v: unknown): v is HubKind => (HUB_KINDS as readonly unknown[]).includes(v)
export const isHubSize = (v: unknown): v is HubSize => (HUB_SIZES as readonly unknown[]).includes(v)

/** What it is for when llama.cpp's chat server does not run it ("makes images"); '' when it does, or when nothing is said. */
export function otherTask({ kind, task }: Pick<HubModel, 'kind' | 'task'>): string {
  if (kind) return kind === 'chat' || kind === 'vision' ? '' : KIND_LABELS[kind].toLowerCase()
  return task ? task.replace(/-/g, ' ') : ''
}

/** A model in a few chips: what it does, how large it is and whether it runs here. What is not known is left out. */
export function hubFacts(m: HubModel, memory: ModelMemory | undefined): Fact[] {
  const other = m.kind ? '' : otherTask(m)
  const about = m.about_bytes ? formatBytes(m.about_bytes) : ''
  const fit = fitTag(m.fit, memory)
  const facts: (Fact | false)[] = [
    !!m.kind && m.kind !== 'chat' && { label: KIND_LABELS[m.kind], icon: KIND_ICONS[m.kind], tone: 'info' },
    !!other && { label: other, tone: 'info' },
    !!m.parameters && { label: formatShortCount(m.parameters), title: `${formatParameters(m.parameters)} parameters` },
    !!m.context_length && { label: `${formatShortCount(m.context_length)} context`, title: 'The longest conversation it can hold, in tokens' },
    !!m.tools && { label: 'Tools', icon: 'tool', title: 'Can use tools' },
    !!m.thinking && { label: 'Thinks', icon: 'thought', title: 'Can think before it answers' },
    !!fit && !!about && { label: `${fit.label} · ~${about}`, tone: FIT_TONE[m.fit!], title: `The usual 4-bit file is about ${about}` },
  ]
  return facts.filter((f) => f !== false)
}
const FIT_TONE: Record<ModelFit, FactTone> = { gpu: 'good', shared: 'warn', too_big: 'bad' }

const SIZE_BANDS: [HubSize, string][] = [['small', 'Small · under 4B'], ['medium', 'Medium · 4B to 15B'], ['large', 'Large · 15B to 40B'], ['huge', 'Very large · over 40B']]

/** The sizes to choose from. What this computer holds is offered only when its memory is known. */
export function sizeOptions(overview: ModelHubOverview | null): ChoiceOption[] {
  const { gpu_parameters: gpu = 0, shared_parameters: all = 0 } = overview?.limits ?? {}
  const upTo = (n: number) => `up to ${Math.floor(n / 1e9)}B`
  return [
    { value: '', label: 'Any size' },
    ...(gpu >= 1e9 ? [{ value: 'gpu', label: `Fits the GPU · ${upTo(gpu)}`, group: 'This computer' }] : []),
    ...(all >= 1e9 ? [{ value: 'memory', label: `Fits at all · ${upTo(all)}`, group: 'This computer' }] : []),
    ...SIZE_BANDS.map(([value, label]) => ({ value, label, group: 'Parameters' })),
  ]
}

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
