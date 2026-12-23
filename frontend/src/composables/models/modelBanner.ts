import type { AdminState } from '../../types/admin'
import type { ModelBanner } from '../../types/model'
import { escapeHtml } from '../../utils/format/format'
import { toModels, toSettings } from '../../router/routes'

// computeModelBanner derives the global persistent warning banner from admin
// state. Saved keys that cannot be read come first, because every cloud model
// then fails for that one reason. Otherwise only the primary model drives it:
//   - critical: neither primary nor fallback set (requests fail)
//   - notice:   primary unset but a fallback exists (using fallback)
//   - null:     primary set (or fallback alone, which is fine)
// A model is only "ok" if it is both set and present in the catalogue, so a
// dangling primary (cleared post-removal) is still treated as unset.
export function computeModelBanner(state: AdminState | null): ModelBanner | null {
  const cfg = state?.config
  if (!cfg) return null

  if (state.secrets_state === 'unreadable') {
    return {
      severity: 'critical',
      message: 'The saved keys cannot be read, so cloud models and connected services will not work.',
      action: { label: 'Fix saved keys', to: toSettings('security') },
    }
  }

  const names = new Set((state?.models ?? []).map((m) => m.name))
  const primaryOk = !!cfg.primary_model && names.has(cfg.primary_model)
  const fallbackOk = !!cfg.fallback_model && names.has(cfg.fallback_model)

  if (!primaryOk && !fallbackOk) {
    return {
      severity: 'critical',
      message:
        'No primary or fallback model set. Requests will fail. Open Models -> Routing to choose a model.',
      html: 'No primary or fallback model set. Requests will fail. Open <strong>Models &rarr; Routing</strong> to choose a model.',
      action: { label: 'Configure models', to: toModels('routing') },
    }
  }
  if (!primaryOk && fallbackOk) {
    // cfg.fallback_model is an operator-chosen registry name. Escape it before
    // embedding in the html variant to keep the v-html boundary safe.
    const fb = escapeHtml(cfg.fallback_model ?? '')
    return {
      severity: 'notice',
      message: `Primary model not set — using fallback "${cfg.fallback_model}". Set a primary in Models -> Routing.`,
      html: `Primary model not set — using fallback <strong>"${fb}"</strong>. Set a primary in <strong>Models &rarr; Routing</strong>.`,
      action: { label: 'Review models', to: toModels('routing') },
    }
  }
  return null
}
