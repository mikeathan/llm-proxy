<script setup lang="ts">
import ScrollStrip from "../common/layout/ScrollStrip.vue"
import { ALL_TAB_LABEL, TABS_LABEL } from "../../constants/dashboard"

// The tabs inside one board: All, then each category. They show once a board has two; a tab is added from the edit bar (DashboardToolbar). A card
// dragged onto a tab (`over`) goes to it.
defineProps<{ board: string; tabs: readonly { id: string; name: string; count: number }[]; active: string | null; over: string | null }>()
const emit = defineEmits<{ (e: "open", id: string | null): void }>()
</script>

<template>
  <ScrollStrip :label="TABS_LABEL(board)" :current="active ?? ''" class="items-center" data-test="card-tabs">
    <button type="button" class="sub-tab" :aria-current="active === null ? 'page' : undefined" data-test="card-tab-all" @click="emit('open', null)">{{ ALL_TAB_LABEL }}</button>
    <button
      v-for="t in tabs" :key="t.id" type="button" :class="['sub-tab gap-1.5', { 'is-over': over === t.id }]" :aria-current="active === t.id ? 'page' : undefined"
      :data-tab-id="t.id" data-test="card-tab" @click="emit('open', t.id)"
    >{{ t.name }}<span class="text-[length:var(--text-micro)] tabular-nums text-faint" aria-hidden="true">{{ t.count }}</span></button>
  </ScrollStrip>
</template>

<style scoped>
.is-over {
  background: rgb(var(--accent-brand) / 0.16);
  color: rgb(var(--text-primary));
  outline: 2px solid rgb(var(--accent-brand));
  outline-offset: -2px;
}
</style>
