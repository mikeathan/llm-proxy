<script setup lang="ts">
import { computed } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import NewsroomStoryActions from "./NewsroomStoryActions.vue"
import { formatRelativeTime } from "../../utils/format/time"
import { safeWebLink } from "../../utils/newsroom/safeLink"
import { storyAnchor } from "../../utils/newsroom/minute"
import { COVERAGE_TICKS, HEADLINE_ONLY_LABEL, UPDATE_LABEL, briefReportedWords, coverageWords, earlierWords, howReportedWords, postedWords } from "../../constants/newsroom"
import type { BriefStory } from "../../types/newsroom"

// One story of an edition: the headline (a link only if it is a real http or https address), what was written about it, who reported it and when. A row of
// ticks, one per outlet, says how widely it was reported before the names are read. A story that changed says what the earlier brief had, and one that several
// outlets reported opens to each one's own headline, so the owner can compare them. All text came from the open internet or a model that read it, so it is
// shown as text. In the reader each story is an anchor a card can link to, and a stop for the j and k keys (data-story); `topic` lets it be tuned.
const props = defineProps<{ story: BriefStory; lead?: boolean; quiet?: boolean; section?: string; anchor?: boolean; topic?: string }>()
const emit = defineEmits<{ (e: "tune", more: boolean, words: string[]): void; (e: "follow", words: string[]): void }>()
const link = computed(() => safeWebLink(props.story.link))
// The earlier headline is worth saying only when it is another one.
const before = computed(() => (props.story.before && props.story.before.headline !== props.story.headline ? props.story.before : null))
const ticks = computed(() => Math.min(props.story.outlets.length, COVERAGE_TICKS))
const headlineClass = computed(() => ["min-w-0 break-words font-semibold text-primary", props.lead ? "text-[length:var(--text-h2,1.75rem)] leading-tight max-sm:text-[length:var(--text-h3,1.25rem)]" : "leading-snug"])
</script>

<template>
  <article :id="anchor ? storyAnchor(story.pool_id) : undefined" class="flex min-w-0 scroll-mt-24 flex-col gap-1.5 py-3 print:break-inside-avoid" :data-story="anchor ? story.pool_id : undefined">
    <div v-if="section || story.update || (story.headline_only && !quiet)" class="flex flex-wrap items-center gap-x-2 gap-y-1">
      <span v-if="section" class="font-mono text-[length:var(--text-small)] uppercase tracking-wider text-accent-brand" data-test="story-section">{{ section }}</span>
      <StatusTag v-if="story.update" state="warning" :label="UPDATE_LABEL" />
      <StatusTag v-if="story.headline_only && !quiet" state="neutral" :label="HEADLINE_ONLY_LABEL" />
    </div>
    <a v-if="link" :href="link" target="_blank" rel="noopener noreferrer" :class="[headlineClass, 'hover:underline focus-visible:outline-none focus-visible:ring-2']">{{ story.headline }}</a>
    <p v-else :class="['m-0', headlineClass]">{{ story.headline }}</p>
    <p v-if="story.summary" :class="['m-0 max-w-[70ch] break-words text-secondary', lead ? '' : 'text-[length:var(--text-small)] leading-relaxed']">{{ story.summary }}</p>
    <p v-if="before" class="m-0 break-words text-[length:var(--text-small)] text-muted" data-test="story-before">{{ earlierWords(formatRelativeTime(before.at), before.headline) }}</p>
    <NewsroomStoryActions :headline="story.headline" :topic="topic" @tune="(more, w) => emit('tune', more, w)" @follow="emit('follow', $event)">
      <!-- Flowing text, not a flex row, so a long list of outlets wraps like a sentence and the time stays on the line with the last outlet. -->
      <p class="m-0 min-w-0 break-words text-[length:var(--text-small)] text-faint">
        <span v-if="ticks" class="mr-2 inline-flex gap-0.5 align-[-0.05em]" role="img" :aria-label="coverageWords(story.outlets.length)" data-test="coverage">
          <span v-for="i in COVERAGE_TICKS" :key="i" :class="['inline-block h-2.5 w-1.5', i <= ticks ? 'bg-text-secondary' : 'bg-bar-track']" />
        </span>
        <span v-if="story.outlets.length">{{ briefReportedWords(story.outlets) }}</span>
        <time v-if="story.posted" :datetime="story.posted" class="whitespace-nowrap"><template v-if="story.outlets.length">&nbsp;· </template>{{ postedWords(formatRelativeTime(story.posted)) }}</time>
      </p>
    </NewsroomStoryActions>
    <details v-if="story.reports?.length" class="text-[length:var(--text-small)] print:hidden" data-test="story-reports">
      <summary class="inline-flex min-h-11 cursor-pointer items-center text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2 sm:min-h-6">{{ howReportedWords(story.reports.length) }}</summary>
      <ul class="m-0 flex list-none flex-col gap-2 border-l border-hairline p-0 pb-1 pl-3">
        <li v-for="(r, i) in story.reports" :key="i" class="min-w-0 break-words">
          <a v-if="safeWebLink(r.link)" :href="safeWebLink(r.link) ?? undefined" target="_blank" rel="noopener noreferrer" class="text-secondary hover:underline focus-visible:outline-none focus-visible:ring-2">{{ r.title || r.outlet }}</a>
          <span v-else class="text-secondary">{{ r.title || r.outlet }}</span>
          <span class="block text-faint">{{ r.outlet }}<template v-if="r.at"> · {{ formatRelativeTime(r.at) }}</template></span>
        </li>
      </ul>
    </details>
  </article>
</template>
