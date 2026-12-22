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
export const DRAFT_DISCARD = 'Discard'
export const draftDiscardQuestion = (title: string, building: boolean) => ({
  title: `Discard “${title}”?`,
  message: building ? 'Its build is stopped. If it is a change of a finished widget, that one stays.' : 'Its code goes with every earlier version of it. This cannot be undone.',
  confirmText: DRAFT_DISCARD,
})
