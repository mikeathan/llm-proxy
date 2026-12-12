import type { LaneKey, LaneKind } from '../types/assistant'

// Display names for the backend run-scheduler enums (runlane.Kind / LaneKey),
// shared by every surface that shows running work (run pill, Overview).
export const RUN_KIND_LABELS: Record<LaneKind, string> = {
  automation: 'Automation',
  followup: 'Follow-up',
  interactive: 'Assistant',
  inbound: 'API caller',
}

export const LANE_LABELS: Record<LaneKey, string> = { local: 'Local', cloud: 'Cloud' }

// Why a run nobody started by hand happened, by the kind the server recorded (models.RunReason); the recorded summary wins when there is one.
export const RUN_REASON_KIND_WORDS: Readonly<Record<string, string>> = {
  followup: 'A follow-up the assistant set for itself',
}
export const RUN_REASON_UNKNOWN = 'Started by the assistant'
export const RUN_REASON_LABEL = 'Why it ran'
