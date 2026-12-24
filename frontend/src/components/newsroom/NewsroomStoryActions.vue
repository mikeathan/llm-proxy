<script setup lang="ts">
import { computed, ref } from "vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import NewsroomStoryTune from "./NewsroomStoryTune.vue"
import { storyWords } from "../../utils/newsroom/storyTuning"
import { STORY_FOLLOW_LABEL, STORY_LESS_LABEL, STORY_MENU_LABEL, STORY_MORE_LABEL } from "../../constants/newsroom"
import type { OverflowMenuItem } from "../../types/ui"

// What the owner can do with one story, behind one ⋯ at every width: more like it, less like it, or follow it on its own. Three words under every story made
// a page of thirty stories read as ninety buttons. The line it closes (who reported it, or a headline) is the slot; the words to pick open under it.
const props = defineProps<{ headline: string; topic?: string }>()
const emit = defineEmits<{ (e: "tune", more: boolean, words: string[]): void; (e: "follow", words: string[]): void }>()
defineSlots<{ default(): unknown }>()
const words = computed(() => storyWords(props.headline))
const can = computed(() => !!props.topic && words.value.length > 0)
const tuning = ref<"more" | "less" | null>(null)
const MENU: OverflowMenuItem[] = [{ id: "more", label: STORY_MORE_LABEL }, { id: "less", label: STORY_LESS_LABEL }, { id: "follow", label: STORY_FOLLOW_LABEL }]
function pick(id: string) {
  if (id === "follow") emit("follow", words.value.slice(0, 3))
  else tuning.value = id as "more" | "less"
}
function apply(picked: string[]) {
  emit("tune", tuning.value === "more", picked)
  tuning.value = null
}
</script>

<template>
  <!-- The button only reaches down (-mb-3), never up: a headline link may be just above this line (docs/learnings/autonomy.md, 2026-11-25). -->
  <div class="flex min-w-0 items-start gap-2">
    <div class="min-w-0 flex-1"><slot /></div>
    <OverflowMenu v-if="can" class="-mb-3 flex-none print:hidden sm:-mt-1 sm:mb-0" :label="STORY_MENU_LABEL" :items="MENU" data-test="story-menu" @select="pick" />
  </div>
  <NewsroomStoryTune v-if="tuning && topic" :words="words" :more="tuning === 'more'" :topic="topic" @apply="apply" @cancel="tuning = null" />
</template>
