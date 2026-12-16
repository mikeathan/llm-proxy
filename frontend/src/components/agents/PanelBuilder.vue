<script setup lang="ts">
import { onMounted } from "vue"
import { useRouter } from "vue-router"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"
import Callout from "../common/feedback/Callout.vue"
import ErrorState from "../common/feedback/ErrorState.vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import PanelPieces from "../panels/PanelPieces.vue"
import BuilderPieceRow from "./BuilderPieceRow.vue"
import ReadExplorer from "./ReadExplorer.vue"
import SourceTestResult from "./SourceTestResult.vue"
import { usePanelBuilder } from "../../composables/agents/usePanelBuilder"
import { useUnsavedChangesGuard } from "../../composables/ui/useUnsavedChangesGuard"
import {
  BUILDER_CANCEL, BUILDER_DATA, BUILDER_MAX_PIECES, BUILDER_NEW_TITLE, BUILDER_NO_PIECES, BUILDER_PANEL, BUILDER_PIECES, BUILDER_PREVIEW, BUILDER_PREVIEW_EMPTY, BUILDER_PUT_ON_HOME,
  BUILDER_READS, BUILDER_REFRESH, BUILDER_SAVE, BUILDER_SEVERAL, BUILDER_SOURCE, BUILDER_CHOOSE, BUILDER_TITLE, PANELS_TITLE,
  builderEditTitle, builderFloorNote, builderPicked, builderPieceCount,
} from "../../constants/panels"
import { toAgentsTools } from "../../router/routes"

// The panel builder (ADR-0147): its own screen in Agents · Tools · Panels, a new panel or a saved one. On the left the data: a source and the list
// of its reads, each saying how many pieces it gives; clicking a read reads it once to explore (search, tree, tables), and clicking a value adds a
// piece, and a table column can become a chart or a list. Pieces stay when another read or source is opened (plan panels-page-tidy, T1). On the
// right the panel: its title, how often it refreshes, its pieces, and a live preview. Saving asks for the passphrase, like every panel change.
const props = defineProps<{ panelId: string; source?: string; read?: string }>()
const router = useRouter()
const b = usePanelBuilder(props.panelId, props.source ? { source: props.source, read: props.read } : undefined)
useUnsavedChangesGuard(b.dirty)
onMounted(b.load)

const back = () => void router.push(toAgentsTools("panels"))
// The read whose answer is open (or on its way) is marked; before the first read nothing is, so nothing looks read that is not.
const isOpen = (name: string) => name === b.read.value && (b.reading.value || !!b.answer.value)

async function save() {
  if (await b.save()) back()
}
</script>

<template>
  <section class="flex flex-col gap-4" data-test="panel-builder" aria-labelledby="builder-heading">
    <header class="flex flex-wrap items-center gap-2">
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="builder-back" @click="back">‹ {{ PANELS_TITLE }}</BaseButton>
      <h2 id="builder-heading" class="m-0 min-w-0 flex-1 truncate text-[length:var(--text-title)] font-semibold text-primary">{{ b.isNew ? BUILDER_NEW_TITLE : builderEditTitle(b.draft.value.title) }}</h2>
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" @click="back">{{ BUILDER_CANCEL }}</BaseButton>
      <BaseButton variant="primary" size="sm" class-name="max-sm:!h-11" :loading="b.saving.value" :disabled="!b.draft.value.pieces.length" data-test="builder-save" @click="save">{{ BUILDER_SAVE }}</BaseButton>
    </header>
    <p v-if="b.saveError.value" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error" data-test="builder-error">{{ b.saveError.value }}</p>

    <LoadingState v-if="b.loading.value" label="Opening the builder" :rows="2" />
    <ErrorState v-else-if="b.loadError.value" title="The builder could not open" :cause="b.loadError.value" next="Go back to the panels and try again." />
    <div v-else class="grid items-start gap-4 lg:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]">
      <section class="flex min-w-0 flex-col gap-3 rounded-[var(--radius-md)] bg-surface-raised p-4" :aria-label="BUILDER_DATA" data-test="builder-data">
        <FormField :label="BUILDER_SOURCE">
          <template #default="{ id }">
            <select :id="id" v-model="b.source.value" class="form-control" data-test="builder-source">
              <option value="" disabled>{{ BUILDER_CHOOSE }}</option>
              <option v-for="s in b.sources.value" :key="s.name" :value="s.name">{{ s.name }}</option>
            </select>
          </template>
        </FormField>
        <p class="m-0 text-[length:var(--text-small)] text-muted" data-test="builder-several">{{ BUILDER_SEVERAL }}</p>
        <ul v-if="b.chosen.value" class="m-0 flex max-h-72 list-none flex-col gap-0.5 overflow-y-auto p-0" :aria-label="BUILDER_READS" data-test="builder-reads">
          <li v-for="r in b.chosen.value.reads" :key="r.name">
            <button
              type="button" :aria-current="isOpen(r.name)" :aria-busy="isOpen(r.name) && b.reading.value"
              :class="['grid w-full min-h-9 grid-cols-[minmax(0,10rem)_minmax(0,1fr)_auto] items-baseline gap-2 rounded-[var(--radius-sm)] px-2 py-1 text-left focus-visible:outline-none focus-visible:ring-2 max-sm:min-h-11 max-sm:grid-cols-[minmax(0,1fr)_auto]',
                       isOpen(r.name) ? 'bg-surface-active text-primary' : 'text-secondary hover:bg-surface-hover']"
              :data-read="r.name" data-test="builder-read-item" @click="b.choose(r.name)"
            >
              <span class="truncate font-mono text-[length:var(--text-small)]">{{ r.name }}</span>
              <span class="truncate text-[length:var(--text-micro)] text-faint max-sm:hidden">{{ r.about }}</span>
              <span class="text-[length:var(--text-micro)]" :class="b.counts.value[r.name] ? 'text-state-success' : 'text-faint'">
                <template v-if="isOpen(r.name) && b.reading.value">…</template>
                <template v-else-if="b.counts.value[r.name]">{{ builderPicked(b.counts.value[r.name]!) }}</template>
              </span>
            </button>
          </li>
        </ul>
        <template v-if="b.answer.value">
          <SourceTestResult v-if="!b.answer.value.ok || b.answer.value.answer === undefined" :test="b.answer.value" />
          <template v-else>
            <p v-if="b.answer.value.asked" class="m-0 break-all max-sm:hidden font-mono text-[length:var(--text-micro)] text-faint">{{ b.answer.value.asked }}</p>
            <ReadExplorer :answer="b.answer.value.answer" base="answer" :picked="b.picked.value" charts @pick="b.pick" @unpick="b.unpick" @column="b.pickColumn" />
          </template>
        </template>
      </section>

      <section class="flex min-w-0 flex-col gap-3 rounded-[var(--radius-md)] bg-surface-raised p-4" :aria-label="BUILDER_PANEL" data-test="builder-panel">
        <FormField :label="BUILDER_TITLE">
          <template #default="{ id }"><input :id="id" v-model="b.draft.value.title" type="text" class="form-control" maxlength="60" autocomplete="off" data-test="builder-title" /></template>
        </FormField>
        <div class="flex flex-wrap items-end gap-3">
          <FormField :label="BUILDER_REFRESH">
            <template #default="{ id }">
              <select :id="id" v-model.number="b.refreshEvery.value" class="form-control w-auto" data-test="builder-refresh">
                <option v-for="c in b.refreshChoices.value" :key="c.value" :value="c.value">{{ c.label }}</option>
              </select>
            </template>
          </FormField>
          <label v-if="b.isNew" class="flex min-h-8 items-center gap-2 text-[length:var(--text-small)] text-secondary">
            <input v-model="b.putOnHome.value" type="checkbox" data-test="builder-put-on-home" /> {{ BUILDER_PUT_ON_HOME }}
          </label>
        </div>
        <p v-if="b.floor.value.every > b.refreshEvery.value && b.refreshEvery.value > 0" class="m-0 text-[length:var(--text-micro)] text-faint" data-test="builder-floor">{{ builderFloorNote(b.floor.value.name, b.floor.value.every) }}</p>

        <div class="flex items-baseline justify-between gap-2">
          <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ BUILDER_PIECES }}</span>
          <span class="text-[length:var(--text-micro)] text-faint">{{ builderPieceCount(b.draft.value.pieces.length, BUILDER_MAX_PIECES) }}</span>
        </div>
        <p v-if="!b.draft.value.pieces.length" class="m-0 text-[length:var(--text-small)] text-muted" data-test="builder-no-pieces">{{ BUILDER_NO_PIECES }}</p>
        <ol v-else class="m-0 flex list-none flex-col gap-2 p-0" aria-label="Pieces">
          <BuilderPieceRow
            v-for="(p, i) in b.draft.value.pieces" :key="i" :piece="p" :index="i" :count="b.draft.value.pieces.length"
            @change="b.setPiece(i, $event)" @move="b.movePiece(i, $event)" @remove="b.removePiece(i)"
          />
        </ol>

        <div class="flex flex-col gap-2 border-t border-hairline pt-3" data-test="builder-preview">
          <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ BUILDER_PREVIEW }}</span>
          <Callout v-if="b.previewError.value" tone="warning" :title="b.previewError.value" />
          <div v-if="b.preview.value" :class="['rounded-[var(--radius-md)] bg-surface p-3', b.previewing.value ? 'opacity-70' : '']" :aria-busy="b.previewing.value">
            <p class="m-0 mb-2 font-semibold text-primary">{{ b.draft.value.title || b.preview.value.title }}</p>
            <PanelPieces :pieces="b.preview.value.pieces" />
          </div>
          <p v-else class="m-0 text-[length:var(--text-small)] text-muted">{{ BUILDER_PREVIEW_EMPTY }}</p>
        </div>
      </section>
    </div>
  </section>
</template>
