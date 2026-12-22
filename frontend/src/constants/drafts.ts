// Words beside the button that saves something the builder made: it is not saved, and how long it can still be.
export const DRAFT_NOT_ADDED = 'Not added yet.'
/** A script's build, which the service holds in memory only; newer builds can push it out sooner, so this is a most. */
export const buildKeptFor = (minutes: number) => `Kept for up to ${minutes} min, then it has to be built again.`
/** A widget, which the service keeps as a draft. */
export const WIDGET_DRAFT_KEPT = 'It is kept under Agents, Tools, Panels until you add or discard it.'
