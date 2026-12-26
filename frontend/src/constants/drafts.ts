import type { ScriptBuildStage } from '../types/agentHousekeeping'
import type { WidgetDraft } from '../types/widgets'

// Words beside the button that saves something the builder made: it is not saved, and how long it can still be.
export const DRAFT_NOT_ADDED = 'Not added yet.'
/** A script's build, which the service holds in memory only; newer builds can push it out sooner, so this is a most. */
export const buildKeptFor = (minutes: number) => `Kept for up to ${minutes} min, then it has to be built again.`
/** A widget, which the service keeps as a draft. */
export const WIDGET_DRAFT_KEPT = 'It is kept under Agents, Tools, Panels until you add or discard it, with the 12 newest.'
/** The Panels page's list of the widgets that are built, or being built, and not added. */
export const DRAFTS_TITLE = 'Widgets not added yet'
export const draftsCount = (n: number) => `${DRAFTS_TITLE} · ${n}`
export const DRAFT_BUILDING = 'building'
export const DRAFT_FAILED = 'not built'
export const DRAFT_RETRY = 'Try again'
/** The one failure that is no draft: the owner stopped the build. */
export const BUILD_CANCELLED = 'cancelled'
export const DRAFT_DISCARD = 'Discard'
const DISCARD_MESSAGE: Record<WidgetDraft['state'], string> = {
  building: 'Its build is stopped. If it is a change of a finished widget, that one stays.',
  failed: 'It was not built, so only its request goes. If it is a change of a finished widget, that one stays.',
  ready: 'Its code goes with every earlier version of it. This cannot be undone.',
}
export const draftDiscardQuestion = (title: string, state: WidgetDraft['state']) => ({
  title: `Discard “${title}”?`,
  message: DISCARD_MESSAGE[state],
  confirmText: DRAFT_DISCARD,
})

/** After this long with no change a running build is said to be stuck, perhaps. */
export const BUILD_QUIET_SECONDS = 90

/** What a running build is doing, in words. */
export const BUILD_STAGES: Record<ScriptBuildStage, string> = {
  waiting: 'Waiting for the model to be free',
  asking: 'Sent to the model',
  loading: 'Loading the model (20 to 30 s)',
  thinking: 'The model is thinking',
  writing: 'The model is writing it',
  testing: 'Checking it',
  fixing: 'The model is writing it again',
  again: 'The first answer could not be used, so the model is asked again',
}
