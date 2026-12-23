<script setup lang="ts">
import ScrollStrip from "../common/layout/ScrollStrip.vue"
import Icon from "../icons/Icon.vue"
import { ADD_TAB_LABEL, ALL_TAB_LABEL, TABS_LABEL } from "../../constants/dashboard"

// The tabs inside one board: All, then each category. They show once a board has two; while the board is edited there is always a way to add one, and a card
// dragged onto a tab (`over`) goes to it.
defineProps<{ board: string; tabs: readonly { id: string; name: string; count: number }[]; active: string | null; editing: boolean; atLimit: boolean; over: string | null }>()
const emit = defineEmits<{ (e: "open", id: string | null): void; (e: "add"): void }>()
</script>

<template>
  <ScrollStrip :label="TABS_LABEL(board)" :current="active ?? ''" class="items-center" data-test="card-tabs">
    <template v-if="tabs.length > 1">
      <button type="button" class="sub-tab" :aria-current="active === null ? 'page' : undefined" data-test="card-tab-all" @click="emit('open', null)">{{ ALL_TAB_LABEL }}</button>
      <button
        v-for="t in tabs" :key="t.id" type="button" :class="['sub-tab gap-1.5', { 'is-over': over === t.id }]" :aria-current="active === t.id ? 'page' : undefined"
        :data-tab-id="t.id" data-test="card-tab" @click="emit('open', t.id)"
      >{{ t.name }}<span class="text-[length:var(--text-micro)] tabular-nums text-faint" aria-hidden="true">{{ t.count }}</span></button>
    </template>
    <button v-if="editing" type="button" class="sub-tab gap-1 disabled:opacity-45" :disabled="atLimit" data-test="add-tab" @click="emit('add')"><Icon name="plus" size="xs" />{{ ADD_TAB_LABEL }}</button>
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
