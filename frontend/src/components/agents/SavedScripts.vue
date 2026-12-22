<script setup lang="ts">
import { computed, onMounted, watch } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import EmptyState from "../common/feedback/EmptyState.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import SearchInput from "../common/forms/SearchInput.vue"
import SegmentedControl from "../common/forms/SegmentedControl.vue"
import RemovedItems from "./RemovedItems.vue"
import ScriptRow from "./ScriptRow.vue"
import { useScriptsPage } from "../../composables/agents/useScriptsPage"
import { useAskPanel } from "../../composables/ui/useAskPanel"
import {
  SCRIPTS_BUILD, SCRIPTS_BUILD_PROMPT, SCRIPTS_EMPTY, SCRIPTS_EMPTY_HINT, SCRIPTS_FILTER, SCRIPTS_KEPT, SCRIPTS_NONE_MATCH, SCRIPTS_SEARCH, SCRIPTS_SELECT, SCRIPTS_SELECT_ALL,
  SCRIPTS_SELECT_DONE, scriptsRemoveSelected, scriptsSelected,
} from "../../constants/scripts"
import type { ScriptsFilter } from "../../types/agentHousekeeping"
import type { ChoiceOption } from "../../types/ui"

// Agents · Tools · Scripts: the scripts the owner added from a chat card (ADR-0152), the newest first, each a row like a panel's (ScriptRow). Chips and a
// search narrow the list. Select puts a tick on every row, and the ticked ones go in one press with one Undo; a list nobody is clearing shows no ticks.
// Build a script opens the assistant beside the page with the sentence begun: a script is only ever written by the builder.
const page = useScriptsPage()
const { ask } = useAskPanel()
const buildOne = () => ask(SCRIPTS_BUILD_PROMPT)
const chips = computed<ChoiceOption[]>(() => page.filters.value.map((f) => ({ value: f.value, label: f.label })))
onMounted(() => void page.load())
watch(page.refreshed, () => void page.load())
</script>

<template>
  <div class="flex flex-col gap-3">
    <LoadingState v-if="page.loading.value" label="Reading the scripts" :rows="2" />
    <ErrorState v-else-if="page.failed.value && !page.scripts.value.length" title="The scripts could not be read" :cause="page.failed.value" next="Reload the page." data-test="saved-scripts-failed" />
    <EmptyState v-else-if="!page.scripts.value.length" :title="SCRIPTS_EMPTY" :body="SCRIPTS_EMPTY_HINT" data-test="saved-scripts-empty">
      <template #action><BaseButton variant="primary" size="sm" icon="plus" class-name="max-sm:!h-11" data-test="scripts-build" @click="buildOne">{{ SCRIPTS_BUILD }}</BaseButton></template>
    </EmptyState>
    <section v-else class="flex flex-col gap-3" data-test="saved-scripts" aria-label="Scripts">
      <header class="flex flex-wrap items-center gap-x-3 gap-y-2">
        <p class="m-0 min-w-0 flex-1 text-[length:var(--text-small)] font-medium text-secondary" :title="SCRIPTS_KEPT" data-test="saved-scripts-count">{{ page.scripts.value.length }}<template v-if="page.limit.value"> of {{ page.limit.value }}</template> saved<template v-if="page.unused.value"> · {{ page.unused.value }} on no panel</template></p>
        <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" :aria-pressed="page.selecting.value" data-test="saved-scripts-select" @click="page.setSelecting(!page.selecting.value)">{{ page.selecting.value ? SCRIPTS_SELECT_DONE : SCRIPTS_SELECT }}</BaseButton>
        <BaseButton variant="primary" size="sm" icon="plus" class-name="max-sm:!h-11" data-test="scripts-build" @click="buildOne">{{ SCRIPTS_BUILD }}</BaseButton>
      </header>
      <div v-if="page.scripts.value.length > 1" class="flex flex-wrap items-center gap-x-3 gap-y-2" data-test="saved-scripts-filters">
        <div v-if="chips.length > 1" class="-mx-1 min-w-0 max-w-full overflow-x-auto px-1 sm:flex-1">
          <SegmentedControl :model-value="page.active.value" :options="chips" :label="SCRIPTS_FILTER" variant="quiet" touch class="w-max whitespace-nowrap" data-test="saved-scripts-chips" @update:model-value="page.filter.value = $event as ScriptsFilter" />
        </div>
        <SearchInput v-model="page.query.value" :label="SCRIPTS_SEARCH" touch class="w-full sm:ml-auto sm:w-64" data-test="saved-scripts-search" />
      </div>
      <div v-if="page.selecting.value" class="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 rounded-[var(--radius-md)] bg-surface-raised px-3 py-1" role="toolbar" aria-label="Selected scripts" data-test="saved-scripts-toolbar">
        <label class="flex cursor-pointer items-center gap-2 text-[length:var(--text-small)] text-primary max-sm:min-h-11">
          <input type="checkbox" class="h-4 w-4 flex-none cursor-pointer focus-visible:outline-none focus-visible:ring-2" :checked="page.allSelected.value" :indeterminate="page.selected.value.length > 0 && !page.allSelected.value" data-test="saved-scripts-all" @change="page.selectAll(($event.target as HTMLInputElement).checked)" />
          {{ SCRIPTS_SELECT_ALL }}
        </label>
        <span role="status" class="font-mono text-[length:var(--text-small)] tabular-nums text-muted">{{ page.selected.value.length ? scriptsSelected(page.selected.value.length) : "" }}</span>
        <BaseButton v-if="page.selected.value.length" variant="danger" size="sm" icon="trash" class-name="ml-auto max-sm:!h-11" :disabled="page.busy.value" data-test="saved-scripts-remove-selected" @click="page.remove(page.selected.value)">{{ scriptsRemoveSelected(page.selected.value.length) }}</BaseButton>
      </div>
      <p v-if="!page.shown.value.length" class="m-0 text-muted" data-test="saved-scripts-none-match">{{ SCRIPTS_NONE_MATCH }}</p>
      <ul v-else class="m-0 flex list-none flex-col divide-y divide-hairline rounded-[var(--radius-md)] border border-hairline p-0">
        <ScriptRow
          v-for="s in page.shown.value" :key="s.id" :script="s" :busy="page.busy.value" :drafting="page.drafting.value === s.id" :problem="page.problems.value[s.id]" :draft="page.drafts.value[s.id]" :change="page.changes.value[s.id]"
          :selecting="page.selecting.value" :ticked="page.ticked.value.has(s.id)" :start-change="(words) => page.change(s, words)" :rename="(title) => page.rename(s, title)"
          @tick="page.tick(s.id, $event)" @toggle="page.toggle(s)" @remove="page.remove([s])" @panel="page.draftPanel(s)" @close-draft="page.closeDraft(s.id)" @close-change="page.closeChange(s.id)" @changed="(id, replaced) => page.changed(s.id, id, replaced)"
        />
      </ul>
    </section>
    <RemovedItems kind="script" label="scripts" />
  </div>
</template>
