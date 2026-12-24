import { compactInterval } from './interval'
import type { NewsroomWatch, NewsroomWatchEdit } from '../../types/newsroom'

/** A stored watch as an edit that changes nothing: a save replaces the whole watch, so a small change (pause, follow again) starts from this. */
export const watchEdit = (w: NewsroomWatch): NewsroomWatchEdit => ({
  name: w.name, sources: w.sources.map((s) => ({ ...s })), interval: compactInterval(w.interval), max_age: compactInterval(w.max_age), enabled: w.enabled, channel: w.channel ?? '', look_for: w.look_for ?? '',
  keywords: [...(w.keywords ?? [])], skip: [...(w.skip ?? [])], quiet_end: w.quiet_end ? compactInterval(w.quiet_end) : '',
  ...(w.examples ? { examples: w.examples } : {}),
})
