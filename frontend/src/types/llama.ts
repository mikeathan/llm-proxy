// What the configured llama-server says about itself (GET /admin/api/engine), and the argument editor's view of it.

export interface LlamaOption {
  /** Every spelling: the short one first, a --no- form last. */
  flags: string[]
  /** The printed placeholder of the value; absent for a switch. */
  value?: string
  choices?: string[]
  default?: string
  help: string
  section: string
}

export interface EngineInfo {
  binary: string
  version: string
  options: LlamaOption[]
  /** Why the program gave no options. */
  error?: string
}

/** One flag with what follows it. The flag is empty for words that belong to none. */
export interface LlamaArg {
  flag: string
  values: string[]
}

/** Something in the arguments that stops the model or does not do what it says, and the arguments with it put right. */
export interface LlamaArgProblem {
  key: string
  message: string
  fix?: { label: string; args: string[] }
}

/** A setting most models need, shown as its own field. */
export interface LlamaCommonField {
  /** The spellings, the one written for a new value last. */
  flags: readonly string[]
  label: string
  hint: string
}
