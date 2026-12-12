// GET /admin/api/attention/held (SPEC-009 1.21): what the attention policy keeps for the digest.
export interface HeldNotice {
  source: string
  topic?: string
  body: string
  connector?: string
  by_name?: boolean
  // In plain words: "quiet hours", "daily limit", "low priority", "night limit".
  reason: string
  // RFC 3339, UTC.
  held_at: string
  count: number
}

export interface HeldList {
  enabled: boolean
  // HH:MM on the owner's clock.
  digest_at: string
  // RFC 3339, UTC; present only while a /mute runs (SPEC-009 1.23).
  muted_until?: string
  // RFC 3339, UTC; present only while the clock is inside the quiet hours (SPEC-009 1.24): when they end.
  quiet_until?: string
  items: HeldNotice[]
}
