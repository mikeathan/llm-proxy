<script setup lang="ts">
import { computed, nextTick, ref, watch } from "vue"
import { useRoute, useRouter } from "vue-router"
import { useActiveWorkspace } from "../../composables/ui/useActiveWorkspace"
import { useDismissable } from "../../composables/ui/useDismissable"
import { arrowFocus } from "../../utils/ui/arrowFocus"
import { toSameSectionIn, toWorkspaces, workspaceLocation } from "../../router/routes"
import Icon from "../icons/Icon.vue"
import MicroLabel from "../common/display/MicroLabel.vue"
import PopoverPanel from "../common/layout/PopoverPanel.vue"

// The workspace chip in the top strip (plan frontend-redesign-v2, V1): which workspace
// the Assistant, Workspace and the ask panel open. Choosing one remembers it and, on a
// workspace page, moves to the same section of the other workspace. A page that is
// about everything (Settings) says "All workspaces" and offers no choice. Creating and
// deleting workspaces stays on the Workspaces page, one link away.
// `plain` is the switcher at the foot of the Assistant's menu: the name alone, no chip, and its list opens above.
withDefaults(defineProps<{ mobile: boolean; plain?: boolean; placement?: "below" | "above" }>(), { plain: false, placement: "below" })

const route = useRoute()
const router = useRouter()
const { workspaces, active, select } = useActiveWorkspace()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const trigger = ref<HTMLButtonElement | null>(null)
const menu = ref<HTMLElement | null>(null)
useDismissable(root, open)

const MENU_ITEM = '[role="menuitemradio"]'
const onMenuKey = (event: KeyboardEvent) => arrowFocus(event, MENU_ITEM)

// A menu takes focus on the workspace in use (the first one when none is), and gives it back to its button when it closes.
watch(open, async (isOpen) => {
  if (isOpen) {
    await nextTick()
    const target = menu.value?.querySelector<HTMLElement>('[aria-checked="true"]') ?? menu.value?.querySelector<HTMLElement>(MENU_ITEM)
    target?.focus()
  } else if (root.value?.contains(document.activeElement) || document.activeElement === document.body) {
    trigger.value?.focus()
  }
})

const allWorkspaces = computed(() => route.meta.workspaceScope === "all")
const onWorkspacePage = computed(() => route.meta.destination === "workspaces" && typeof route.params.ws === "string")

function choose(id: string) {
  select(id)
  open.value = false
  if (onWorkspacePage.value && id !== route.params.ws) void router.push(toSameSectionIn(workspaceLocation(route), id))
}
</script>

<template>
  <span v-if="allWorkspaces" class="chip text-muted">
    <MicroLabel class="max-md:hidden">Workspace</MicroLabel>
    <span class="max-sm:hidden">All workspaces</span><span class="sm:hidden">All</span>
  </span>

  <div v-else-if="active" ref="root" class="relative flex-none">
    <button
      ref="trigger"
      type="button"
      aria-haspopup="menu"
      aria-controls="workspace-menu"
      :aria-expanded="open"
      :aria-label="`Workspace: ${active}. Change workspace`"
      :class="['chip', { 'chip--plain': plain }]"
      class="text-primary transition-colors hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2"
      @click="open = !open"
    >
      <MicroLabel v-if="!plain" class="max-md:hidden">Workspace</MicroLabel>
      <span class="max-w-[10rem] truncate">{{ active }}</span>
      <Icon name="chevron-down" size="xs" />
    </button>

    <PopoverPanel v-if="open" id="workspace-menu" title="Workspace" width="sm:w-[280px]" align="left" :placement="placement" @close="open = false">
      <div ref="menu" role="menu" aria-label="Workspaces" @keydown="onMenuKey" class="flex max-h-[50vh] flex-col gap-0.5 overflow-y-auto p-1.5">
        <button
          v-for="workspace in workspaces"
          :key="workspace.id"
          type="button"
          role="menuitemradio"
          :aria-checked="workspace.id === active"
          :aria-current="workspace.id === active ? 'true' : undefined"
          :tabindex="workspace.id === active ? 0 : -1"
          :class="['choice', { 'choice--current': workspace.id === active }]"
          @click="choose(workspace.id)"
        >{{ workspace.id }}</button>
      </div>
      <RouterLink
        :to="toWorkspaces()"
        class="px-3 py-2.5 font-mono text-[length:var(--text-small)] text-accent-info-text hover:underline focus-visible:outline-none focus-visible:ring-2"
        @click="open = false"
      >Manage workspaces</RouterLink>
    </PopoverPanel>
  </div>
</template>

<style scoped>
.chip { @apply inline-flex h-[30px] flex-none items-center gap-2 rounded-[var(--radius-md)] bg-surface-raised px-2.5 font-mono text-[length:var(--text-small)]; }
.chip--plain { @apply h-8 max-w-full bg-transparent font-sans text-[length:var(--text-body)] font-medium max-sm:h-11; }
.choice { @apply flex min-h-10 w-full items-center rounded-[var(--radius-md)] px-2.5 text-left font-mono text-[length:var(--text-small)] text-secondary hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2; }
.choice--current { @apply bg-surface-active text-primary; box-shadow: inset 2px 0 0 rgb(var(--accent-brand)); }
</style>
