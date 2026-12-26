<script setup lang="ts">
import { computed } from "vue"
import DetailToggle from "../netaudit/DetailToggle.vue"
import NetauditToolbar from "../netaudit/NetauditToolbar.vue"
import { boardHasDetail, stackSourcesOf } from "../../domain/dashboard"
import { HOME_BOARD_ID } from "../../constants/dashboard"
import type { DashboardBoard, DashboardCardDef } from "../../types/dashboard"

// Technical detail on or off (one remembered choice for Network and Radio) and Help, for a board that holds a stack's cards. The button appears only when a card on
// the board changes with it (`detail` in the card catalogue); Help belongs to Network. A stack with sub-tabs (Network) shows it at the end of the sub-tab
// row; Radio shows it above its board (DashboardStackChrome).
const props = defineProps<{ board: DashboardBoard; defs: ReadonlyMap<string, DashboardCardDef> }>()
const stacks = computed(() => stackSourcesOf(props.board, props.defs))
const detail = computed(() => boardHasDetail(props.board, props.defs))
</script>

<template>
  <div v-if="board.id !== HOME_BOARD_ID && (stacks.network || (stacks.radio && detail))" class="flex justify-end" data-test="stack-toolbar">
    <NetauditToolbar v-if="stacks.network" :detail="detail" />
    <DetailToggle v-else />
  </div>
</template>
