<script setup lang="ts">
import { computed } from "vue"
import OverflowMenu from "../common/buttons/OverflowMenu.vue"
import { BRIEF_DELETE_THIS_LABEL, BRIEF_MORE_LABEL, MAKE_ANOTHER_LABEL, briefDeleteOlderWords } from "../../constants/newsroom"
import type { OverflowMenuItem } from "../../types/ui"

// One ⋯ button in the brief's masthead row for its rare actions: write a new one now (the scheduled brief comes on its own), delete the brief on
// screen, or delete the older ones of the same brief. It only says which the owner picked; the page asks before anything is deleted, and shows a
// write's progress itself, so the item is disabled while one runs.
// olderCount only says whether older briefs are listed: the list holds the newest few, so it is not the number the server would delete.
const props = defineProps<{ olderCount: number; editionName: string; writing: boolean }>()
const emit = defineEmits<{ (e: "delete", older: boolean): void; (e: "write"): void }>()

const items = computed<OverflowMenuItem[]>(() => [
  { id: "write", label: MAKE_ANOTHER_LABEL, disabled: props.writing, dataTest: "write-now" },
  { id: "delete-this", label: BRIEF_DELETE_THIS_LABEL, danger: true, separated: true, dataTest: "brief-delete-this" },
  ...(props.olderCount > 0 ? [{ id: "delete-older", label: briefDeleteOlderWords(props.editionName), danger: true, dataTest: "brief-delete-older" }] : []),
])

function pick(id: string) {
  if (id === "write") emit("write")
  else emit("delete", id === "delete-older")
}
</script>

<template>
  <OverflowMenu :label="BRIEF_MORE_LABEL" :items="items" width="sm:w-[300px]" data-test="brief-more" @select="pick" />
</template>
