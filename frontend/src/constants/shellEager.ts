// The few values the app shell needs on first load from files that are otherwise one view's wording (netaudit.ts, newsroom.ts).
// They live here so the shell does not import those big files: a static import of one constant drags the whole file (105 KB and
// 50 KB of source) into the first-load chunk (docs/learnings/admin-ui.md, 2026-12-10). The files re-export them, so every other
// importer is unchanged.

/** Heading of the Activity card (netaudit wording), also the dashboard card's title. */
export const ACTIVITY_TITLE = 'What happened lately'

/** How often the unread-briefs badge asks the server. */
export const BRIEF_UNREAD_POLL_MS = 30000

/** How often the unread-alerts badge asks the server. */
export const ALERTS_UNREAD_POLL_MS = 30000

/** How often the Lab's tab asks the server while a build is waited for, and otherwise. */
export const LAB_ACTIVITY_BUSY_MS = 5000
export const LAB_ACTIVITY_IDLE_MS = 30000
/** What the Lab's tab is said to show. */
export const LAB_MARK_WORDS = { building: 'an experiment is being built', ready: 'an experiment is finished', failed: 'an experiment could not be built' } as const

/** The words on the unread badges in the navigation. */
export const unreadAlertsWords = (count: number): string => (count === 1 ? '1 unread alert' : `${count} unread alerts`)
export const unreadBriefWords = (count: number): string => (count === 1 ? '1 new brief' : `${count} new briefs`)
export const CRITICAL_HOME_DOT = 'Something in the latest brief needs a look'
