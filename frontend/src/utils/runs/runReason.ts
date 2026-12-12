import { RUN_REASON_KIND_WORDS, RUN_REASON_UNKNOWN } from '../../constants/runs'
import type { RunReason } from '../../types/dispatcher'

/** The plain words for why a run nobody started by hand happened: the recorded summary, else the words for its kind, else a neutral line. */
export function runReasonWords(reason: RunReason): string {
  return reason.summary?.trim() || RUN_REASON_KIND_WORDS[reason.kind] || RUN_REASON_UNKNOWN
}
