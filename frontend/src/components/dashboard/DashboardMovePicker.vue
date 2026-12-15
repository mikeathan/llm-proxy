<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import { MOVE_PICKER_HERE, MOVE_PICKER_HINT, MOVE_PICKER_EMPTY } from "../../constants/dashboard"
import type { MovePickerSection } from "../../types/dashboard"

// A small map of the board for moving one card: sections as rows, columns as slots drawn at their widths with the titles of the cards already in them,
// so "column 2" is never abstract. Tapping a slot puts the card at the end of that column. It is a dialog (focus goes in, the arrow keys step between
// the slots, Escape closes, the owner puts focus back on the button that opened it), and it is the same on a phone and a wide screen.
const props = defineProps<{ title: string; sections: MovePickerSection[]; where: string }>()
const emit = defineEmits<{ (e: "pick", section: string, column: number): void; (e: "close"): void }>()

const root = ref<HTMLElement | null>(null)
const key = (section: string, column: number) => `${section}|${column}`
const nameOf = (s: MovePickerSection, i: number) => s.name || `Section ${i + 1}`
const slotLabel = (s: MovePickerSection, i: number, c: number) => {
  const where = s.columns.length > 1 ? `${nameOf(s, i)}, column ${c + 1}` : nameOf(s, i)
  const titles = s.columns[c]!.titles
  return `${where} (${titles.length ? titles.join(", ") : MOVE_PICKER_EMPTY})`
}
const slots = () => [...(root.value?.querySelectorAll<HTMLButtonElement>("[data-slot]") ?? [])]
onMounted(async () => {
  await nextTick()
  const all = slots()
  ;(all.find((b) => b.dataset.slot === props.where) ?? all[0])?.focus()
})
// Arrow keys walk the slots in reading order; Tab stays inside the dialog.
function onKey(e: KeyboardEvent) {
  const all = [...slots(), ...(root.value?.querySelectorAll<HTMLButtonElement>("[data-picker-close]") ?? [])]
  const at = all.indexOf(document.activeElement as HTMLButtonElement)
  const step = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0
  if (step) {
    e.preventDefault()
    const slotsOnly = slots()
    const i = slotsOnly.indexOf(document.activeElement as HTMLButtonElement)
    slotsOnly[(i + step + slotsOnly.length) % slotsOnly.length]?.focus()
  } else if (e.key === "Tab" && all.length) {
    e.preventDefault()
    all[(at + (e.shiftKey ? -1 : 1) + all.length) % all.length]?.focus()
  }
}
const here = computed(() => props.where)
</script>

<template>
  <div class="move-picker" data-test="move-picker">
    <div class="move-picker__backdrop" @click="emit('close')" />
    <div ref="root" role="dialog" aria-modal="true" :aria-label="`Move ${title} to`" class="move-picker__panel" @keydown.esc.stop="emit('close')" @keydown="onKey">
      <div class="flex items-center justify-between gap-2">
        <h3 class="m-0 truncate font-mono text-[length:var(--text-small)] font-medium text-primary">Move {{ title }} to…</h3>
        <BaseButton data-picker-close variant="ghost" size="sm" data-test="move-picker-close" @click="emit('close')">Cancel</BaseButton>
      </div>
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ MOVE_PICKER_HINT }}</p>
      <div class="flex max-h-[50vh] flex-col gap-3 overflow-y-auto">
        <section v-for="(s, i) in sections" :key="s.id" :aria-label="nameOf(s, i)">
          <p class="m-0 mb-1 font-mono text-[length:var(--text-micro)] uppercase tracking-[var(--tracking-micro)] text-muted">{{ nameOf(s, i) }}</p>
          <div class="move-picker__row" :style="{ gridTemplateColumns: s.columns.map((c) => `${c.width}fr`).join(' ') }">
            <button
              v-for="(c, ci) in s.columns"
              :key="ci"
              type="button"
              :class="['move-picker__slot', { 'move-picker__slot--here': here === key(s.id, ci) }]"
              :data-slot="key(s.id, ci)"
              :aria-label="slotLabel(s, i, ci)"
              :aria-current="here === key(s.id, ci) ? 'true' : undefined"
              @click="emit('pick', s.id, ci)"
            >
              <span v-if="here === key(s.id, ci)" class="move-picker__tag">{{ MOVE_PICKER_HERE }}</span>
              <span v-for="(t, ti) in c.titles" :key="ti" class="move-picker__title">{{ t }}</span>
              <span v-if="!c.titles.length" class="text-muted">{{ MOVE_PICKER_EMPTY }}</span>
            </button>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<style scoped>
.move-picker {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: flex;
  align-items: flex-end;
  justify-content: center;
}
.move-picker__backdrop {
  position: absolute;
  inset: 0;
  background: rgb(0 0 0 / 0.45);
}
.move-picker__panel {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  width: 100%;
  padding: 1rem 1rem calc(1rem + env(safe-area-inset-bottom));
  border-radius: 16px 16px 0 0;
  background: rgb(var(--surface-raised));
  border-top: 1px solid rgb(var(--border-control));
  font-family: var(--font-mono);
}
@media (min-width: 768px) {
  .move-picker {
    align-items: center;
  }
  .move-picker__panel {
    max-width: 36rem;
    border-radius: var(--radius-md);
    border: 1px solid rgb(var(--border-control));
  }
}
.move-picker__row {
  display: grid;
  gap: 0.5rem;
}
.move-picker__slot {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 0.25rem;
  min-height: 3.5rem;
  min-width: 0;
  padding: 0.5rem;
  text-align: left;
  font-size: var(--text-small);
  color: rgb(var(--text-primary));
  background: rgb(var(--surface-hover) / 0.5);
  border: 1px solid rgb(var(--border-control));
  border-radius: var(--radius-md);
  cursor: pointer;
}
.move-picker__slot:hover {
  border-color: rgb(var(--accent-brand));
}
.move-picker__slot:focus-visible {
  outline: 2px solid rgb(var(--accent-brand));
  outline-offset: 1px;
}
.move-picker__slot--here {
  border-color: rgb(var(--accent-brand));
  background: rgb(var(--accent-brand) / 0.1);
}
.move-picker__tag {
  align-self: flex-start;
  font-size: var(--text-micro);
  text-transform: uppercase;
  letter-spacing: var(--tracking-micro);
  color: rgb(var(--accent-brand));
}
.move-picker__title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
