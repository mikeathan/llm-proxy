import type { ModelTuneState, ModelValueSource, TuneGoal, TuneKind } from '../types/modelTune'
import type { ChoiceOption, StatusState } from '../types/ui'

export const VALUES_TITLE = 'Values in force'
export const VALUES_LOADING = 'Reading what the model runs with'
export const VALUES_CAPTION = 'Settings of the saved model'
export const VALUES_UNREAD = 'The values in force could not be read'
export const VALUES_ORDER = 'For the saved model. A setting saved here wins, then a llama-server argument, then what the model file recommends, then the default of llama-server. A chat from another program can still send its own.'
export const VALUES_NOTHING_SET = 'Nothing is set, so everything is at the default of llama-server.'
export const VALUES_NOT_USED = 'Not used'
export const VALUES_REST = 'At the default of llama-server'
export const VALUES_NO_DEFAULTS = 'The defaults of llama-server are not known'
export const VALUES_MAY_SHRINK = 'or less, to fit the free memory'
export const VALUES_NO_OTHERS = '—'

export const VALUE_SOURCE_LABELS: Record<ModelValueSource, string> = {
  app: 'Saved here',
  arguments: 'Argument',
  file: 'Model file',
  server: 'llama-server',
}
/** The argument source when the model has none of its own. */
export const ENGINE_ARGUMENT_LABEL = 'Engine argument'

export const VALUE_LABELS: Record<string, string> = {
  context: 'Context size',
  gpu_layers: 'GPU layers',
  batch: 'Batch size',
  micro_batch: 'Micro batch size',
  temperature: 'Temperature',
  top_k: 'Top K',
  top_p: 'Top P',
  min_p: 'Min P',
  repeat_penalty: 'Repeat penalty',
  repeat_last_n: 'Repeat window',
  xtc_probability: 'XTC probability',
  xtc_threshold: 'XTC threshold',
  mirostat: 'Mirostat',
  mirostat_lr: 'Mirostat learning rate',
  mirostat_ent: 'Mirostat entropy',
  samplers: 'Order of samplers',
  cache_keys: 'Chat memory, keys',
  cache_values: 'Chat memory, values',
  fit: 'Fit to the free memory',
  fit_target: 'Kept free on the graphics card, in MB',
  threads: 'Processor threads',
  batch_threads: 'Processor threads for reading',
  drafting: 'Drafting ahead',
  draft_model: 'Drafting model',
  draft_size: 'Tokens drafted at a time',
}

export const TUNE_POLL_MS = 5000
export const TUNE_TITLE = 'Tune this model'
export const TUNE_INTRO = 'Tries other arguments and measures them. It runs only while nobody uses a model, gives way at once to a chat or a job, and goes on afterwards. It changes nothing by itself: you choose “Use these settings”, then save the model.'
export const TUNE_NEVER = 'Not tuned yet'
export const TUNE_LOADING = 'Reading the last tune'
export const TUNE_UNREAD = 'The tune could not be read'
export const TUNE_KIND_LABEL = 'How far to go'
export const TUNE_KINDS: readonly (ChoiceOption & { value: TuneKind })[] = [{ value: 'quick', label: 'Quick' }, { value: 'full', label: 'Full' }]
export const TUNE_KIND_NOTES: Record<TuneKind, string> = {
  quick: 'Finds the fastest arguments that fit the memory and do not change the answers: how the model is split between the graphics card and the processor, drafting ahead (MTP), threads and batch sizes.',
  full: 'Finds the fastest arguments, then also tries settings that can change the answers, and checks them with ten small tasks done three times each. A temperature saved for the model in the app is kept.',
}
export const TUNE_LIMIT_LABEL = 'Time limit'
export const TUNE_LIMITS: readonly number[] = [15, 30, 60, 120, 240]
export const TUNE_LIMIT_NOTE = (limit: string): string => `At most ${limit}. It ends sooner when nothing is left to try, and waiting does not count.`
export const TUNE_KEEP_FREE_LABEL = 'Keep free on the graphics card'
export const TUNE_KEEP_FREE_NONE = 'No limit'
/** In MB; 0 is no limit. */
export const TUNE_KEEP_FREE: readonly number[] = [0, 1024, 2048, 3072, 4096, 6144, 8192]
export const TUNE_KEEP_FREE_NOTE = 'More kept free can mean a slower model.'
export const TUNE_AGAIN = 'Measure all again'
export const TUNE_AGAIN_NOTE = '“Tune now” reuses what is measured already.'
/** From this much on, other programs make a comparison doubtful. */
export const TUNE_BUSY_PERCENT = 20
export const TUNE_BUSY_TITLE = 'The computer was busy'
export const TUNE_BUSY_NOTE = (percent: string): string => `Other programs used up to ${percent} of the processor just before a measurement, so the comparison may be wrong. Choose “${TUNE_AGAIN}” when the computer is quiet.`
/** The model's speed as it is set now, and with the suggested arguments once there are some. */
export const TUNE_SPEED_NOW = (answers: string, reads: string): string => `Speed now: answers at ${answers} and reads at ${reads} tokens/s.`
export const TUNE_SPEED_THEN = (answers: [string, string], reads: [string, string]): string => `Answers: ${answers.join(' → ')} tokens/s. Reads: ${reads.join(' → ')} tokens/s.`
export const TUNE_STEP_WORDS = { speed: 'Measuring speed', answers: 'Checking answers' } as const
export const TUNE_GOALS: Record<TuneGoal, string> = { quality: 'Quality', balanced: 'Balanced', performance: 'Performance' }
export const TUNE_GOALS_TITLE = 'Best for each goal'
export const TUNE_GOALS_NOTE = 'A small difference in right answers counts as luck, so only a clear one changes a choice. Balanced keeps at least 80% of the fastest speed.'
export const TUNE_KEEP = 'What the model has now'
export const TUNE_BY_ANSWERS = 'Right answers against speed'
export const TUNE_RIGHT = 'Right answers'
export const TUNE_SPEED = 'Speed'
export const TUNE_SPEED_HINT = 'Speed is a share of the fastest here.'
export const TUNE_START = 'Tune now'
export const TUNE_STOP = 'Stop'
export const TUNE_USE = 'Use these settings'
export const TUNE_BACK = 'Go back to the settings from before'
export const TUNE_BACK_HINT = 'This model runs with what the tune found.'
export const TUNE_UNTESTED = 'Speed only, quality not tested'
export const TUNE_FASTER_TITLE = 'Faster settings found'
export const TUNE_FREER_TITLE = 'Settings that keep the graphics card free'
export const TUNE_WORKING_TITLE = 'Settings that work found'
export const TUNE_SAVE_NEXT = 'The settings are in the editor. They count once the model is saved.'
export const TUNE_SAVE = 'Save model'
export const TUNE_NOTHING_BETTER = 'Nothing it tried was clearly faster than the arguments this model has, so there is nothing to apply.'
export const TUNE_SERVER_CHOICE = 'left to llama-server'
/** What an absent argument means where that is not a choice of llama-server. */
export const TUNE_ABSENT: Record<string, string> = { drafting: 'off', draft_model: 'none' }
export const TUNE_AS_NOW = 'As set now'
/** The arguments the model has, less the ones that draft (MTP). */
export const TUNE_UNDRAFTED = 'without drafting ahead'
/** The fastest arguments that leave the answers as they are; after a full tune a goal can have others. */
export const TUNE_SUGGESTED = 'Faster'
/** The suggested ones when they are slower. */
export const TUNE_SUGGESTED_FREER = 'Keeps the card free'
export const TUNE_OUTDATED = 'Out of date'
export const TUNE_OUTDATED_HINT = 'Out of date: measured with another model file, computer, llama.cpp build or environment variables than there is now.'
export const TUNE_BY_ARGS = 'Speed by arguments'
export const TUNE_BY_LENGTH = 'Speed by length of chat'
export const TUNE_BY_LENGTH_HINT = 'A chat gets longer with every message. A longer bar is faster.'
export const TUNE_READS = 'Reads, tokens/s'
export const TUNE_WRITES = 'Answers, tokens/s'
export const TUNE_MEMORY = 'Memory'
export const TUNE_CARD_FREE = 'Card free'
/** How many out-of-date sets of arguments the charts still show. */
export const TUNE_OLD_ROWS = 5

export const TUNE_STATE_LABELS: Record<ModelTuneState, string> = {
  waiting: 'Waiting',
  running: 'Measuring',
  done: 'Finished',
  stopped: 'Stopped',
  failed: 'Failed',
}
export const TUNE_STATE_TAGS: Record<ModelTuneState, StatusState> = { waiting: 'queued', running: 'running', done: 'success', stopped: 'neutral', failed: 'error' }
