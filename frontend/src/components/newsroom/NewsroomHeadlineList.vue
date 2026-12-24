<script setup lang="ts">
import NewsroomStoryActions from "./NewsroomStoryActions.vue"
import StatusTag from "../common/display/StatusTag.vue"
import { formatRelativeTime } from "../../utils/format/time"
import { safeWebLink } from "../../utils/newsroom/safeLink"
import { storyAnchor } from "../../utils/newsroom/minute"
import { UPDATE_LABEL, leadOutletsWords } from "../../constants/newsroom"
import type { BriefStory } from "../../types/newsroom"

// The stories of a section that came as a headline and nothing more: one compact line each, so a bare headline does not take the room of a written story.
defineProps<{ stories: BriefStory[]; label: string; topicOf: (s: BriefStory) => string | undefined }>()
const emit = defineEmits<{ (e: "tune", story: BriefStory, more: boolean, words: string[]): void; (e: "follow", words: string[]): void }>()
</script>

<template>
  <div class="flex min-w-0 flex-col" data-test="headline-list">
    <h3 class="m-0 pt-3 text-[length:var(--text-small)] font-medium text-muted">{{ label }}</h3>
    <ul class="m-0 grid list-none gap-x-8 p-0 md:grid-cols-2">
      <li v-for="s in stories" :id="storyAnchor(s.pool_id)" :key="s.pool_id" class="flex min-w-0 scroll-mt-24 flex-col border-b border-hairline py-2" :data-story="s.pool_id" data-test="headline-row">
        <NewsroomStoryActions :headline="s.headline" :topic="topicOf(s)" @tune="(more, w) => emit('tune', s, more, w)" @follow="emit('follow', $event)">
          <a v-if="safeWebLink(s.link)" :href="safeWebLink(s.link) ?? undefined" target="_blank" rel="noopener noreferrer" class="break-words text-primary hover:underline focus-visible:outline-none focus-visible:ring-2">{{ s.headline }}</a>
          <span v-else class="break-words text-primary">{{ s.headline }}</span>
          <span class="flex flex-wrap items-center gap-x-2 text-[length:var(--text-small)] text-faint">
            <StatusTag v-if="s.update" state="warning" :label="UPDATE_LABEL" />
            <span>{{ leadOutletsWords(s.outlets) }}<template v-if="s.posted"> · {{ formatRelativeTime(s.posted) }}</template></span>
          </span>
        </NewsroomStoryActions>
      </li>
    </ul>
  </div>
</template>
