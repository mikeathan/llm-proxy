// The settings a local model runs with and what decides each (GET /admin/api/models/values).

export const MODEL_VALUE_SOURCES = ['app', 'arguments', 'file', 'server'] as const
/** Who decides a setting, in the order they win. */
export type ModelValueSource = (typeof MODEL_VALUE_SOURCES)[number]

export interface ModelValue {
  // Stays first: after a line without a semicolon the CRAP scanner reads "in_force" as the operator "in" and fails.
  /** Empty when nothing sets it and llama-server did not say its default. */
  in_force: string
  /** The setting's id ("temperature"); an unknown one is shown as it is. */
  setting: string
  source: ModelValueSource
  app?: string
  arguments?: string
  file?: string
  default?: string
  /** llama-server may start with less than this, to fit the free memory. */
  may_shrink?: boolean
}

export interface ModelValues {
  model: string
  settings: ModelValue[]
  /** The arguments are the engine's default ones, not the model's own. */
  args_from_defaults: boolean
  file_error?: string
  engine_error?: string
}

/** One row of the table: the value that holds, who set it, and what the others say. */
export interface ModelValueRow {
  setting: string
  label: string
  value: string
  from: string
  others: string
}

// The tune of a local model (GET /admin/api/models/tune): what was measured, and what it suggests.

export type ModelTuneState = 'waiting' | 'running' | 'done' | 'stopped' | 'failed'

export interface TuneChange {
  setting: string
  /** Empty is llama-server's own choice. */
  from: string
  to: string
}

export interface TunePreset {
  args: string[]
  changes: TuneChange[] | null
  /** The share of the time saved; 0 when the arguments it began with did not run, below 0 when it takes longer to keep the card free. */
  faster: number
}

export type TuneKind = 'quick' | 'full'
export type TuneGoal = 'quality' | 'balanced' | 'performance'

/** One set of arguments worth comparing: its speed, its answers, and the goals it is the best choice for. */
export interface TuneOption {
  args: string[]
  changes: TuneChange[] | null
  /** The time the speed questions took. */
  seconds: number
  faster: number
  /** So many of the asked tasks were done right; asked is 0 while the answers are not checked. */
  passed: number
  asked: number
  goals?: TuneGoal[]
}

/** What the owner asks of a tune. */
export interface TuneWish {
  kind: TuneKind
  /** For a full tune; a quick one has its own. */
  limit_minutes?: number
  /** To leave free on the graphics card; 0 is no limit. */
  keep_free_mb: number
  /** Measure everything once more instead of going on with what is known. */
  again?: boolean
}

export interface ModelTune {
  kind: TuneKind
  state: ModelTuneState
  /** What it is busy with while it runs. */
  step?: 'speed' | 'answers'
  /** The arguments that step is about. */
  trying?: string[]
  reason?: string
  started_at: string
  limit_minutes: number
  keep_free_mb: number
  /** The time it had the model; waiting does not count. */
  spent_seconds: number
  base_args: string[] | null
  base_from_defaults?: boolean
  context_room?: number
  preset?: TunePreset
  options?: TuneOption[]
}

export interface TunePoint {
  prompt_tokens: number
  read_per_second: number
  write_per_second: number
  seconds: number
}

export interface TuneMeasurement {
  args: string[] | null
  lengths: number[] | null
  at: string
  memory_mb?: number
  /** Left free on the graphics card with the model loaded; absent when there is none that can be read. */
  card_free_mb?: number
  /** How busy other programs kept the processor just before. */
  busy_percent?: number
  points?: TunePoint[]
  failure?: string
  /** Made with another model file, computer, llama.cpp build or environment than there is now. */
  outdated: boolean
}

export interface ModelTuneView {
  tune: ModelTune | null
  measurements: TuneMeasurement[]
  /** What the saved model starts with now. */
  args: string[]
  computer?: string
  build?: string
  error?: string
  quick_limit_minutes: number
  default_limit_minutes: number
  min_limit_minutes: number
  max_limit_minutes: number
  default_keep_free_mb: number
}

/** One set of arguments in the charts: the mean of its measurements. */
export interface TuneRow {
  key: string
  label: string
  current: boolean
  suggested: boolean
  /** What the suggested ones are called; empty for the others. */
  tag: string
  outdated: boolean
  read: number
  write: number
  memoryMb: number
  /** Null when it is not known. */
  cardFreeMb: number | null
  points: TunePoint[]
  failure: string
}

/** One option in the chart of answers against speed. */
export interface TuneChoice {
  /** Its number in the chart and in the table under it. */
  number: number
  label: string
  /** The model runs with it now. */
  current: boolean
  /** Right answers and speed, both in percent; the speed is a share of the fastest option's. */
  right: number
  speed: number
  option: TuneOption
}

/** One line of a chart of speed by chat length. */
export interface SpeedLine {
  label: string
  suggested: boolean
  values: number[]
}

/** Arguments for the editor's draft: a set of its own, or the engine's default ones. */
export interface ArgsChoice {
  args: string[]
  defaults: boolean
}
