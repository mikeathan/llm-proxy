// Pure sandboxing-domain helpers shared by the host Security page and the
// automation form. All logic is deterministic and framework-free so it is unit-
// testable; types come from src/types (single export source).
import type { SandboxSurface, SandboxingConfig } from '../types/admin'

export const ENFORCEMENT_NONE = 'none'

// UI label for a surface with no mechanism reported by the backend.
export const SURFACE_NOT_REPORTED = 'not reported by backend'
// UI words for a surface the host enforces and for one it does not.
export const SURFACE_BLOCKED = 'Blocked'
export const SURFACE_OFF = 'Not blocked'
// UI word for a surface the host limits in part: its reason says what is left.
export const SURFACE_LIMITED = 'Limited'

// Backend defaults for fields an older/missing settings doc does not carry.
// filesystem/network are intentionally left undecided (absent) so the PUT omits
// them and the backend keeps its per-key semantics.
export function defaultSandboxingConfig(): SandboxingConfig {
  return {
    enabled: true,
    functional: true,
    max_memory_mb: 2048,
    max_storage_gb: 2,
    egress_proxy: 0,
    egress_allow_domains: [],
    egress_deny_domains: [],
  }
}

// normalizeSandboxingConfig rebuilds a config with every editable key present in
// a fixed order. That gives JSON.stringify a stable key, which is what the
// dirty-check relies on, and fills backend defaults. Undecided *bool keys stay
// ABSENT (deleted, not `undefined`) so a round-trip PUT never turns "undecided"
// into an explicit value and the JSON stays clean.
export function normalizeSandboxingConfig(raw: Partial<SandboxingConfig> | undefined): SandboxingConfig {
  const cfg: SandboxingConfig = {
    enabled: raw?.enabled ?? true,
    functional: raw?.functional ?? true,
    max_memory_mb: raw?.max_memory_mb ?? 2048,
    max_storage_gb: raw?.max_storage_gb ?? 2,
    egress_proxy: raw?.egress_proxy ?? 0,
    egress_allow_domains: raw?.egress_allow_domains ?? [],
    egress_deny_domains: raw?.egress_deny_domains ?? [],
  }
  if (raw?.filesystem !== undefined) cfg.filesystem = raw.filesystem
  if (raw?.network !== undefined) cfg.network = raw.network
  // Kept through the round trip: the server replaces the whole block with what it is sent, so a key left out here would be reset by
  // any save of an unrelated switch.
  if (raw?.unix_sockets !== undefined) cfg.unix_sockets = raw.unix_sockets
  if (raw?.egress_only !== undefined) cfg.egress_only = raw.egress_only
  return cfg
}

// State predicates mirror backend semantics: an absent key is undecided —
// filesystem undecided resolves ON, network undecided resolves ALLOWED-legacy.

export function isNetworkAllowed(cfg: SandboxingConfig): boolean {
  return cfg.network === undefined || cfg.network === true
}

export function isNetworkDecided(cfg: SandboxingConfig): boolean {
  return cfg.network !== undefined
}

// Unix sockets are refused to the programs agents run unless the operator wrote true: an absent key is the safe state.
export function isUnixSocketsAllowed(cfg: SandboxingConfig): boolean {
  return cfg.unix_sockets === true
}

export function isFilesystemOn(cfg: SandboxingConfig): boolean {
  return cfg.filesystem === undefined || cfg.filesystem === true
}

// Host-network switch explicitly OFF (the hard ceiling). Automation grants are
// inert while this is true, regardless of any per-run grant.
export function isHostNetworkOff(cfg: SandboxingConfig): boolean {
  return cfg.network === false
}

// Enforcement labels from the backend Effective projection (SPEC-006 §II.7.4).
// formatSandboxSurface says in plain words whether something is blocked, for the
// Effective card: "Blocked (<mechanism>)" or "Not blocked: <reason>".
// sandboxSurfaceShort is the same without the detail, for a tag.

export function isSurfaceEnforced(surface: SandboxSurface | undefined): boolean {
  return !!surface?.mechanism && surface.mechanism !== ENFORCEMENT_NONE
}

export function formatSandboxSurface(surface: SandboxSurface | undefined): string {
  if (!surface) return SURFACE_NOT_REPORTED
  if (isSurfaceEnforced(surface)) return `${SURFACE_BLOCKED} (${surface.mechanism})`
  if (surface.reason) return `${SURFACE_OFF}: ${surface.reason}`
  return SURFACE_OFF
}

// formatSandboxLimit is formatSandboxSurface for a surface that stays partly open when it is enforced, so the reason is always shown.
export function formatSandboxLimit(surface: SandboxSurface | undefined): string {
  if (!isSurfaceEnforced(surface) || !surface?.reason) return formatSandboxSurface(surface)
  return `${SURFACE_LIMITED} (${surface.mechanism}): ${surface.reason}`
}

export function sandboxSurfaceShort(surface: SandboxSurface | undefined): string {
  return isSurfaceEnforced(surface) ? SURFACE_BLOCKED : SURFACE_OFF
}
