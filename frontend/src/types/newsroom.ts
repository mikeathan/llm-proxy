import type { RouteLocationNamedRaw } from 'vue-router'

// The Newsroom as /admin/api/newsroom/* reports it (stacks/newsroom: watches, the watch view and the feed view model).

export const SOURCE_KINDS = ['feed', 'hackernews', 'mastodon', 'mastodonuser', 'newssearch', 'page', 'telegram', 'xsearch'] as const
export type SourceKind = (typeof SOURCE_KINDS)[number]

export interface NewsroomSource {
  kind: SourceKind
  target: string
  label?: string
  /** A Mastodon tag's or account's server, such as mastodon.social; a news search's region, such as en-GB. */
  instance?: string
}

/** The words the watch form shows for one kind of source. */
export interface SourceKindInfo {
  label: string
  targetLabel: string
  hint: string
}

/** What a watch's last run did, in the server's words. */
export type WatchStatus = 'baseline' | 'nothing_new' | 'in_feed' | 'sent' | 'send_failed' | 'no_channel' | 'analysis_failed' | 'failing'

export interface NewsroomWatch {
  id: number
  name: string
  sources: NewsroomSource[]
  /** A duration such as "1h0m0s". */
  interval: string
  /** How old a post may be and still be news, a duration such as "72h0m0s". */
  max_age: string
  enabled: boolean
  /** What the owner wants to know about, in their words; absent means every new item counts. */
  look_for?: string
  /** An item must contain one of these to be looked at (lower case), and is dropped if it contains one of skip. */
  keywords?: string[]
  skip?: string[]
  /** The connector type notices go through; absent means the feed only. */
  channel?: string
  /** Posts the owner judged, newest first, as their titles; the model sees them beside look_for. */
  examples?: NewsroomExamples
  last_run?: string
  last_status?: WatchStatus
  last_detail?: string
  /** One sentence per source the last check could not read; kept while the check itself answered from the others. */
  last_problems?: string[]
  /** What the last check covered: sources it has and read, those still waiting their turn, posts dropped for having no text, new posts held for the next check. */
  last_coverage?: NewsroomCoverage
  last_new?: number
  /** When the watch last found something. */
  last_found?: string
  /** How long it may find nothing before it switches itself off, a duration such as "168h0m0s"; absent means never. */
  quiet_end?: string
  /** When it switched itself off for having found nothing; absent while it runs or when the owner paused it. */
  ended?: string
  /** A check the owner asked for: under way, or how it ended in the last few minutes. */
  check?: NewsroomCheck
}

/** A "Check now", which runs on the server: the page reads it on the watch until it ends. */
export interface NewsroomCheck {
  running: boolean
  /** "waiting" answers a check made inside a source's minimum gap between reads; it is never stored on a watch. */
  status?: WatchStatus | 'waiting'
  detail?: string
  new: number
  ended_at?: string
}

export interface NewsroomCoverage {
  sources: number
  read: number
  waiting?: number
  failed?: number
  no_text?: number
  held?: number
}

/** What a create or a save sends. The interval is a duration such as "1h". */
export interface NewsroomWatchEdit {
  name: string
  sources: NewsroomSource[]
  interval: string
  max_age: string
  enabled: boolean
  channel: string
  look_for: string
  keywords: string[]
  skip: string[]
  /** Switch off after finding nothing for this long, such as "168h"; "" never does. */
  quiet_end: string
  /** Sent by the watch form, which shows and edits them; a save replaces the stored lists. */
  examples?: NewsroomExamples
}

/** Posts the owner judged for a watch: want ("Should have matched") and skip ("Not for me"). */
export interface NewsroomExamples {
  want?: string[]
  skip?: string[]
}

export interface NewsroomAlsoSeen {
  source: string
  link?: string
  at: string
}

export interface NewsroomEntry {
  id: number
  watch_id: number
  at: string
  source: string
  title: string
  link?: string
  text?: string
  /** When the source says the post was published; absent when it gave no date. `at` is when the watch found it. */
  posted?: string
  /** The model's short reason the item matches what the watch looks for. */
  why?: string
  /** The model's own short headline (shown in place of the title) and one-or-two-sentence summary (shown when opened). The original title, link and text are kept. */
  headline?: string
  summary?: string
  /** True for an item shown from the watch's first check: it was already there, so nothing was announced. */
  first?: boolean
  /** A changed fact, when the model step found one. */
  was?: string
  now?: string
  also_seen?: NewsroomAlsoSeen[]
  sent?: boolean
  read?: boolean
  /** The model judged it not to be what the watch looks for: kept aside (with `why` as the reason), out of Alerts until the owner puts it back. */
  left_out?: boolean
  /** Its message has not gone yet: the send failed or no channel took it, and it is tried again. */
  waiting?: boolean
}

/** One watch's findings on one day: the newest first, every earlier one beneath it. */
export interface NewsroomWatchDay {
  watch_id: number
  watch: string
  updates: number
  unread: number
  current: NewsroomEntry
  earlier?: NewsroomEntry[]
  last_at: string
}

export interface NewsroomDay {
  /** YYYY-MM-DD in the zone the screen asked for. */
  day: string
  label: string
  updates: number
  unread: number
  watches: NewsroomWatchDay[]
}

export interface NewsroomFeedFilter {
  watch: number | null
  unreadOnly: boolean
  /** Only the last N calendar days (1 is today); null shows everything the feed keeps (30 days). */
  days: number | null
  /** The items the model left out instead of the alerts; the two never mix. */
  leftOut?: boolean
}

/** The Alerts counts: unread alerts, and the items the model left out that are kept. */
export interface AlertCounts {
  unread: number
  leftOut: number
}

/** A finding with the watch it belongs to, for a list that mixes watches. */
export interface Headline {
  watch: string
  entry: NewsroomEntry
}

/** One item of a source preview. */
export interface SourceSample {
  title: string
  link?: string
  text?: string
  at?: string
}

/** Something the owner can pick to fill a source: a feed a page advertises, or a tag a server lists. */
export interface SourceChoice {
  value: string
  label: string
  note?: string
}

/** What a look-up found (stacks/newsroom/sources/lookup.go). target and instance are the cleaned-up values a save would keep. */
export interface SourcePreview {
  found: boolean
  target?: string
  instance?: string
  title?: string
  sample: SourceSample[]
  choices: SourceChoice[]
  problem?: string
}

/** The tags a Mastodon server offers while the owner types. */
export interface SourceSuggestion {
  choices: SourceChoice[]
  problem?: string
}

/** How to use one kind of source: what it is for, the steps to fill it in, and an example of what to type. */
export interface SourceGuide {
  name: string
  goodFor: string
  steps: readonly string[]
  example: string
  note?: string
}

// The Briefs module as /admin/api/newsroom/briefs/* reports it (stacks/newsroom/brief: editions, topics and the editions already made).

/** Which bundled artwork a section gets. */
export type PlateKind = 'world' | 'economy' | 'tech' | 'politics' | 'science' | 'paper' | 'watch' | 'home'

/** One outlet's own headline for a story. */
export interface BriefReport {
  outlet: string
  title?: string
  link?: string
  at?: string
}

/** One story of an edition. Everything but the headline and summary is the collected story's own data. */
export interface BriefStory {
  pool_id: number
  headline: string
  /** Empty for a story with no source text: nothing was written about it. */
  summary?: string
  link?: string
  posted?: string
  /** Each outlet that reported it. */
  outlets: string[]
  headline_only?: boolean
  /** Shown before, and more outlets report it now. */
  update?: boolean
  /** What an earlier edition said about an update, and when. */
  before?: { headline: string; at: string }
  /** How the outlets put it, newest first; only on a story two or more reported. */
  reports?: BriefReport[]
}

/** One line of "In one minute", with the place in the brief it leads to. */
export interface BriefMinuteLine {
  key: 'top' | 'changed' | 'day'
  label: string
  text: string
  /** An anchor on the page. */
  to: string
}

export interface BriefSection {
  kind: 'news'
  topic_id: number
  name: string
  category?: string
  stories: BriefStory[]
  /** When the topic was last collected. */
  as_of?: string
  /** What the reader should know: stale, never collected, or not written by the model. */
  note?: string
  /** One sentence per source that could not be read. */
  problems?: string[]
}

/** One watch's part of an edition: how many findings, the newest, and the sources it could not read. */
export interface BriefWatchLine {
  watch: string
  new: number
  headline?: string
  summary?: string
  link?: string
  at?: string
  problems?: string[]
}

/** How much a Home fact matters, set by the core from its own table (ADR-0084): critical is serious on its own, check is worth a look, info is routine. */
export type BriefHomeLevel = 'critical' | 'check' | 'info'

/** One fact of the Home block. */
export interface BriefHomeLine {
  id: string
  count?: number
  words: string
  /** Absent on an edition written before levels existed; read as routine. */
  level?: BriefHomeLevel
}

/** An edition as it was made; reading one asks nothing of the model. */
export interface BriefIssue {
  id: number
  edition_id: number
  name: string
  made_at: string
  /** The moment it was made for (its ready time); absent for one written by hand. */
  ready_for?: string
  /** When the owner first read it; absent while unread. */
  read_at?: string
  top?: BriefStory[]
  sections: BriefSection[]
  /** What the watches found since the previous edition; absent when the edition does not ask. */
  watches?: BriefWatchLine[]
  /** The core's fixed facts about the network and Radio: a count and the core's own sentence for an id; absent when the edition does not ask. */
  home?: BriefHomeLine[]
  /** The owner's own reminders for the day; absent when the edition does not ask. */
  day?: BriefDay
  /** The next hours at the owner's place; absent when the edition does not ask. */
  weather?: BriefWeather
  /** How many different outlets reported the stories the edition could choose from; absent on older editions. */
  outlets_read?: number
  model_calls: number
  /** When the short summary went to the edition's connector; absent while it has not. */
  sent_at?: string
  /** Why the summary has not gone: the connector refused it, it failed (tried again), or it gave up; "nothing" is an issue with nothing to say (no send was made); absent otherwise. */
  send_state?: 'refused' | 'failed' | 'gave_up' | 'nothing'
}

/** A chip for something that needs a look outside the brief (failed automation runs, alerts no connector took), with the page that fixes it. */
export interface BriefChip {
  key: 'failed_runs' | 'blocked'
  label: string
  to: RouteLocationNamedRaw
}

/** The newest edition made for one edition and whether the owner read it: what a tab's dot and the dashboard card ask, without the edition itself. */
export interface BriefLatest {
  edition_id: number
  name: string
  issue_id: number
  made_at: string
  read: boolean
  /** Ids of the critical home facts of that edition (fixed ids, no sentence); absent when there is none. */
  critical?: string[]
}

/** One of the owner's own reminders for the day: the time it falls due as "15:04" and the owner's own words. */
export interface BriefDayItem {
  clock: string
  title: string
  repeats?: boolean
}

/** "Your day": today's reminders, or tomorrow's for an evening brief. `unavailable` says Reminders was off or could not be read, which is not a quiet day. */
export interface BriefDay {
  tomorrow?: boolean
  unavailable?: boolean
  items: BriefDayItem[]
}

/** One hour of the weather: `condition` is one of the core's words; a value the service did not give has its `has_` flag off and must not be shown. */
export interface BriefWeatherHour {
  time: string
  condition: string
  has_temperature?: boolean
  temperature?: number
  has_rain_chance?: boolean
  rain_chance?: number
  has_feels_like?: boolean
  feels_like?: number
  has_wind?: boolean
  wind_kmh?: number
  /** The service says this hour is dark: the art shows the moon, not the sun. Absent means day. */
  night?: boolean
}

/** One day of the weather, with the same rule for a value not given. The sun times are moments, absent when not known. */
export interface BriefWeatherDay {
  date: string
  condition: string
  has_high?: boolean
  high?: number
  has_low?: boolean
  low?: number
  has_rain_chance?: boolean
  rain_chance?: number
  sunrise?: string
  sunset?: string
}

/** The weather block: a forecast (`view`), or `unavailable` when weather is set up but could not be read this time (never drawn as fine weather). Weather that is not set up makes no block. */
export interface BriefWeather {
  unavailable?: boolean
  view?: { place: string; hours: BriefWeatherHour[]; days?: BriefWeatherDay[]; attribution: string; stale?: boolean; age_minutes?: number }
}

export interface BriefEdition {
  id: number
  name: string
  /** A time of day such as "07:00", read in the stack's timezone. */
  ready_by: string
  /** Weekdays it is made on, 0 is Sunday. */
  days: number[]
  /** Durations such as "2h0m0s". */
  collect_every: string
  collect_for: string
  sections: { kind: 'news'; topic_id: number }[]
  enabled: boolean
  /** Adds the Your watches block. */
  watches?: boolean
  /** Adds the Home block: the core's counts about the network and Radio. */
  home?: boolean
  /** Adds the Your day block: the owner's reminders for the day. */
  day?: boolean
  /** Leaves out the weather block, which is otherwise on (while Settings → Weather is set up); absent means on. */
  no_weather?: boolean
  /** The connector type a short summary of each scheduled brief goes to ("telegram"); absent sends none. */
  send_to?: string
  /** Reading settings, with the server's defaults filled in: stories in a section, top stories, how long a shown story stays out and how old a story may be
   * (durations such as "24h0m0s"). */
  stories_per_section: number
  top_stories: number
  repeat_after: string
  max_story_age: string
}

/** An edition's reading settings in the form's units: stories per section, top stories, and two spans in hours. */
export interface BriefReading {
  stories: number
  top: number
  repeatHours: number
  ageHours: number
}

/** One feed read from an OPML file. */
export interface OpmlFeed {
  label: string
  target: string
}

/** How something is followed: written up in the brief, an alert at once, or both. */
export type FollowMode = 'brief' | 'alerts' | 'both'

/** What the Follow form sends: the words to follow, how, and the details each way needs. */
export interface BriefFollowEdit {
  text: string
  mode: FollowMode
  /** The brief section it goes in; empty uses the words themselves. */
  section: string
  /** A feed address to read as well; empty for none. */
  feed: string
  /** For an alert: what it should be about, in the owner's words (optional), and the connector to tell ("" is Alerts only). */
  lookFor: string
  channel: string
  /** For an alert: switch off by itself once the story has gone quiet. */
  untilQuiet: boolean
}

/** One written edition in a list: enough to pick it, never its stories. */
export interface BriefIssueSummary {
  id: number
  edition_id: number
  made_at: string
  read: boolean
}

/** How far a write by hand has got: reading the topics not read lately, or writing a section (the top stories last, with no section). */
export interface BriefWriteStep {
  stage: 'reading' | 'writing'
  done: number
  total: number
  section?: string
}

/** One write of an edition by hand, as GET .../briefs/jobs says it. */
export interface BriefJob {
  edition_id: number
  state: 'writing' | 'done' | 'failed'
  step: BriefWriteStep
  issue_id?: number
  problem?: string
  started_at: string
  ended_at?: string
}

/** Where a link into the brief lands: an edition, and in it a section (its first topic's id) or a story (its pool id). */
export interface BriefPlace {
  edition?: number
  section?: number
  story?: number
}

export interface BriefTopic {
  id: number
  name: string
  category?: string
  queries?: string[]
  region?: string
  sources?: NewsroomSource[]
  ignore?: string[]
  last_collected?: string
  last_new?: number
  last_problems?: string[]
  /** How each of its sources and searches answered last time. */
  health?: BriefSourceHealth[]
}

/** One source of a topic as it last answered. */
export interface BriefSourceHealth {
  name: string
  kind: SourceKind
  read_at: string
  /** The date of its newest story; absent when it gave none. */
  newest?: string
  items: number
  problem?: string
  failing_since?: string
}

/** One source of a topic in words: failing (it could not be read), quiet (it answers and brings nothing new) or ok. */
export interface SourceHealthLine {
  name: string
  state: 'failing' | 'quiet' | 'ok'
  words: string
}

export interface SourceHealthSummary {
  words: string
  lines: SourceHealthLine[]
  bad: boolean
}

/** A ready-made topic: its name and section, its searches, and well-known sites named as the built-in list names them. */
export interface BriefStarter {
  name: string
  section: string
  queries: readonly string[]
  sites: readonly string[]
}

/** One source the topic form offers: the built-in list (builtin) and the owner's own (an id, so it can be removed). A feed target is an address; a news search's is the search. */
export interface BriefSource {
  id?: number
  label: string
  category: string
  kind: 'feed' | 'newssearch'
  target: string
  builtin: boolean
}

/** The stack's daily limit of model calls (watches and briefs together): the owner's setting, 0 meaning the default, and the bounds. */
export interface BriefSettings {
  model_calls_per_day: number
  default: number
  max: number
}

/** What a topic create or save sends. */
export interface BriefTopicEdit {
  name: string
  category: string
  queries: string[]
  region: string
  sources: NewsroomSource[]
  ignore: string[]
}

/** What an edition create or save sends. The durations are strings such as "2h". */
export interface BriefEditionEdit {
  name: string
  ready_by: string
  days: number[]
  enabled: boolean
  watches: boolean
  home: boolean
  day: boolean
  /** True leaves the weather block out; false (the default) keeps it. */
  no_weather: boolean
  /** "telegram", or "" to send nothing. */
  send_to: string
  collect_every: string
  collect_for: string
  sections: { kind: 'news'; topic_id: number }[]
  stories_per_section: number
  top_stories: number
  repeat_after: string
  max_story_age: string
}

/** A section of the brief as the owner sees it: the topics that share a section name, or one topic that has none (its own name is its section). */
export interface SectionGroup {
  key: string
  label: string
  topics: BriefTopic[]
  own: boolean
}

/** What the Briefs page says first about the brief on screen: is it today's, and does anything need pressing? */
export interface BriefStatus {
  /** 'fresh' is today's brief; 'old' is from an earlier day and says so loudly; 'none' has no brief yet. */
  tone: 'fresh' | 'old' | 'none'
  title: string
  detail: string
  /** When the next one is written automatically, as a sentence; also said at the end of the brief. */
  next: string
}
