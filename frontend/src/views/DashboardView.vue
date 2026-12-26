<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, provide, ref, watch } from "vue"
import { useRoute } from "vue-router"
import PageHeader from "../components/common/layout/PageHeader.vue"
import LoadingState from "../components/common/feedback/LoadingState.vue"
import Callout from "../components/common/feedback/Callout.vue"
import DashboardBoardTabs from "../components/dashboard/DashboardBoardTabs.vue"
import DashboardToolbar from "../components/dashboard/DashboardToolbar.vue"
import DashboardGrid from "../components/dashboard/DashboardGrid.vue"
import CardCatalogue from "../components/dashboard/CardCatalogue.vue"
import DashboardStackChrome from "../components/dashboard/DashboardStackChrome.vue"
import DashboardStackToolbar from "../components/dashboard/DashboardStackToolbar.vue"
import { CARD_DEFS, CARD_DEFS_BY_ID, KNOWN_CARD_IDS } from "../components/dashboard/cardRegistry"
import { PANEL_FALLBACK_TITLE, panelCardDef, usePanelCards } from "../composables/panels/usePanelCards"
import { isPanelCard, panelCardId, panelIdOf } from "../domain/panels"
import { canvasCardDef } from "../composables/canvas/useCanvasCards"
import { canvasPinCount } from "../composables/canvas/usePinCanvas"
import { useEnabledStacks } from "../composables/stacks/useEnabledStacks"
import { useDashboard } from "../composables/dashboard/useDashboard"
import { boardTabs, cardsToOffer, groupOf, newShippedCards, templateOf, viewOf } from "../domain/dashboard"
import { BOARD_VIEWS } from "../components/dashboard/boardViews"
import { ARRANGE_DONE_LABEL, ARRANGE_LABEL, BOARD_CHOICE_LABEL, CARD_MISSING, CARD_REMOVED, CARD_MISSING_ADD, DASHBOARD_EYEBROW, DASHBOARD_PANEL_ACTIONS, DASHBOARD_TITLE, MAX_BOARDS, RESET_ALL_CONFIRM, NEW_CARDS_ADD, NEW_CARDS_DISMISS, NEW_CARDS_TITLE } from "../constants/dashboard"
import { useConfirm } from "../composables/ui/useConfirm"
import { useToast } from "../composables/useToast"
import { usePersistedState } from "../composables/ui/usePersistedState"
import { usePhoneFill } from "../composables/ui/usePhoneFill"
import { useResponsiveLayout } from "../composables/ui/useResponsiveLayout"
import BaseButton from "../components/common/buttons/BaseButton.vue"
import SelectInput from "../components/common/forms/SelectInput.vue"
import type { DashboardCardDef } from "../types/dashboard"

// The dashboard: boards (tabs) of cards. Home mixes cards from every part of the system; a stack ships its own board from the same cards.
// The stack pages keep control and settings and link here for the views. The layout belongs to the server, so it follows the owner to every
// browser; the board that is open is remembered per browser, and `?board=` opens one (the stack pages link to theirs).
const route = useRoute()
const stacks = useEnabledStacks()
const panelCards = usePanelCards()
// The shipped cards and the owner's panels. A panel card on a board whose panel the list does not have (not read yet, or a removal the page has not
// caught up with) still gets an entry for as long as it is on the board, so it draws and says so itself instead of vanishing mid-load; once the list has
// been read, such a card is taken off the board (dropCardsOfGonePanels).
const defs = computed(() => {
  const all = new Map(CARD_DEFS_BY_ID)
  for (const def of panelCards.defs()) all.set(def.id, def)
  for (const b of d.layout.value?.boards ?? []) {
    for (const c of b.cards) {
      if (isPanelCard(c.id) && !all.has(c.id)) all.set(c.id, panelCardDef({ id: panelIdOf(c.id), title: PANEL_FALLBACK_TITLE, pieces: [] }))
      const canvas = canvasCardDef(c)
      if (canvas) all.set(c.id, canvas)
    }
  }
  return all
})
const d = useDashboard(KNOWN_CARD_IDS, stacks.on, () => defs.value)
// A panel card deletes its panel from its own settings: its card then leaves every board, and the list of panels is read again.
provide(DASHBOARD_PANEL_ACTIONS, { removeEverywhere: (cardId) => d.removeEverywhere(cardId), reloadPanels: async () => { await panelCards.load() } })
// A card or board of a stack with nothing switched on is not offered (one already on a board stays, and says it is off itself).
const offeredCards = computed(() => cardsToOffer([...CARD_DEFS, ...panelCards.defs()], stacks.on.value))
const onBoard = computed(() => new Set(d.board.value?.cards.map((c) => c.id)))
const grid = ref<InstanceType<typeof DashboardGrid> | null>(null)
const shipped = computed(() => !!d.board.value && !!templateOf(d.board.value.id))
// A board that is one page (the Newsroom's brief and feed, ADR-0089) shows its view in place of the grid: it has no cards to add, move or reset, and
// each view carries its own link to where it is set up ("Set up the brief", "Set up the feed").
const view = computed(() => {
  const id = d.board.value ? viewOf(d.board.value.id) : undefined
  return id ? BOARD_VIEWS[id] : null
})

// A view that fills a phone (Around me's map, an open experiment of the Lab) leaves no room for the title and the tabs: both boards and Edit move into the app's top strip. While the
// board is edited the page is as on any other board.
const { filled, place: stripPlace, wanted } = usePhoneFill()
const { breakpoint } = useResponsiveLayout()
const fills = computed(() => breakpoint.value === "base" && !!view.value && (view.value.fillsPhone || wanted.value) && !d.arrange.value)
watch(fills, (on) => { filled.value = on }, { immediate: true })
onBeforeUnmount(() => { filled.value = false })
const boardChoices = computed(() =>
  boardTabs(d.boards.value, stacks.on.value).flatMap((t) => (t.subTabs.length ? t.subTabs.map((s) => ({ value: s.id, label: s.label, group: t.label })) : [{ value: t.id, label: t.label }])),
)

// A stack page can link to one card (`?card=`). The layout is the owner's, so the card may not be on their saved board (it was added after the board was
// saved): say so, with the way to add it, instead of leaving a link that shows nothing.
const wantedCard = computed(() => {
  const id = route.query.card
  return typeof id === "string" ? (CARD_DEFS_BY_ID.get(id) ?? null) : null
})
const missingCard = computed(() => (wantedCard.value && d.board.value && !onBoard.value.has(wantedCard.value.id) ? wantedCard.value : null))

// A saved copy of a shipped board does not have the cards added since it was saved: say so once, and let the owner add them or not. What was offered
// is remembered per browser, so a card they decline (or removed on purpose) does not come back.
const SEEN_VERSION = 1
const offered = usePersistedState<Record<string, string[]>>("dashboard-offered-cards", {
  version: SEEN_VERSION,
  parse: (data) => (data && typeof data === "object" && !Array.isArray(data) ? (data as Record<string, string[]>) : null),
  fallback: {},
})
const newCards = computed(() => (d.board.value ? newShippedCards(d.board.value, offered.value[d.board.value.id] ?? [], stacks.on.value, CARD_DEFS_BY_ID) : []))
function settleNewCards(add: boolean) {
  const board = d.board.value
  if (!board) return
  for (const id of newCards.value) {
    const def = CARD_DEFS_BY_ID.get(id)
    if (add && def) addCard(def)
  }
  offered.value = { ...offered.value, [board.id]: [...(offered.value[board.id] ?? []), ...newCards.value] }
}

const { confirm } = useConfirm()
async function resetEverything() {
  if (await confirm({ ...RESET_ALL_CONFIRM, type: "warning" })) await d.resetAll()
}

// A card taken off the board says so, with Undo: the trash button sits beside the height buttons, so a slip is easy to take back.
const toast = useToast()
function removeCard(cardId: string) {
  const title = defs.value.get(cardId)?.title ?? cardId
  toast.undoable(CARD_REMOVED(title), d.remove(cardId))
}

function addCard(def: DashboardCardDef) {
  d.add({ id: def.id, cols: def.cols, rows: def.rows })
}

onMounted(async () => {
  const [, , panelsRead] = await Promise.all([d.load(), stacks.load(), panelCards.load()])
  if (panelsRead) dropCardsOfGonePanels()
  openFromAddress()
})
// A panel can go without its card being used (its script was removed, or it was deleted from the Panels page or the chat); the card would stay on the
// board saying "This panel was deleted". Once the list of panels has been read, a card of a panel that is not in it is taken off every board.
function dropCardsOfGonePanels() {
  const have = new Set(panelCards.panels.value.map((p) => panelCardId(p.id)))
  const gone = new Set<string>()
  for (const b of d.layout.value?.boards ?? []) for (const c of b.cards) if (isPanelCard(c.id) && !have.has(c.id)) gone.add(c.id)
  d.removeAllEverywhere([...gone])
}
watch(() => route.query.board, openFromAddress)
// A canvas pinned from the ask panel while this page is open: read the layout again, or the next move or resize would save the old one over it.
watch(canvasPinCount, () => void d.load())
// A stack page links to its board. A layout saved before that board shipped does not have it, so following the link adds the shipped board
// (the owner asked for it by following the link; the same board is in the Add board menu). A board that is not shipped is not made up.
function openFromAddress() {
  const id = route.query.board
  if (typeof id === "string") d.open(id)
  // A link to one card opens the tab it is on.
  if (wantedCard.value) d.showCard(wantedCard.value.id)
}
</script>

<template>
  <div :class="fills ? 'flex min-h-0 flex-1 flex-col' : 'flex flex-col gap-4'">
    <template v-if="fills">
      <h1 class="sr-only">{{ DASHBOARD_TITLE }}</h1>
      <Teleport v-if="stripPlace" :to="stripPlace">
        <SelectInput class="strip-boards" :model-value="d.board.value!.id" :options="boardChoices" :label="BOARD_CHOICE_LABEL" data-test="board-choice" @update:model-value="d.open" />
        <BaseButton variant="ghost" icon="edit" icon-only :label="ARRANGE_LABEL" data-test="arrange" @click="d.arrange.value = true" />
      </Teleport>
    </template>
    <!-- Reading shows only Edit; it turns into Done while the edit bar under the tabs holds everything that changes the board. -->
    <PageHeader v-else class="print:hidden" :eyebrow="DASHBOARD_EYEBROW" :title="DASHBOARD_TITLE">
      <template v-if="d.board.value" #actions>
        <BaseButton
          :variant="d.arrange.value ? 'primary' : 'ghost'"
          :icon="d.arrange.value ? undefined : 'edit'"
          :aria-pressed="d.arrange.value"
          data-test="arrange"
          @click="d.arrange.value = !d.arrange.value"
        >{{ d.arrange.value ? ARRANGE_DONE_LABEL : ARRANGE_LABEL }}</BaseButton>
      </template>
    </PageHeader>

    <Callout v-if="missingCard" class="print:hidden" tone="info" :title="CARD_MISSING(missingCard.title)">
      <template #actions><BaseButton variant="secondary" data-test="add-wanted-card" @click="addCard(missingCard)">{{ CARD_MISSING_ADD }}</BaseButton></template>
    </Callout>
    <Callout v-if="newCards.length" class="print:hidden" tone="info" :title="NEW_CARDS_TITLE(newCards.map((id) => CARD_DEFS_BY_ID.get(id)!.title))">
      <template #actions>
        <BaseButton variant="secondary" data-test="add-new-cards" @click="settleNewCards(true)">{{ NEW_CARDS_ADD }}</BaseButton>
        <BaseButton variant="ghost" data-test="dismiss-new-cards" @click="settleNewCards(false)">{{ NEW_CARDS_DISMISS }}</BaseButton>
      </template>
    </Callout>
    <Callout v-if="d.error.value" :class="['print:hidden', { 'flex-none': fills }]" tone="warning" title="Showing the standard boards"><span data-test="dashboard-error">{{ d.error.value }}</span></Callout>
    <LoadingState v-if="d.loading.value && !d.layout.value" label="Loading the dashboard" :rows="3" />
    <template v-else-if="d.board.value">
      <DashboardBoardTabs
        v-if="!fills"
        class="print:hidden"
        :boards="d.boards.value"
        :active-id="d.board.value.id"
        :arrange="d.arrange.value"
        :stacks-on="stacks.on.value"
        @open="d.open"
        @remove="d.removeBoardById"
        @rename="d.rename"
      >
        <template #trailing><DashboardStackToolbar :board="d.board.value" :defs="defs" /></template>
      </DashboardBoardTabs>
      <DashboardToolbar
        v-if="d.arrange.value"
        class="print:hidden"
        :cards="!view"
        :arrangement="d.arrangement.value"
        :shipped="shipped"
        :spacing="d.board.value.spacing ?? 'normal'"
        :board-name="d.board.value.name"
        :offered="d.offeredBoards.value"
        :at-limit="d.boards.value.length >= MAX_BOARDS"
        :can-undo="d.canUndo.value"
        @arrange="d.arrangeBoard"
        @tidy="d.tidy"
        @undo="d.undo"
        @shipped="d.resetBoard"
        @spacing="d.setSpacing"
        :tabs-full="d.tabsFull.value"
        @add-tab="grid?.addTab()"
        @add-board="d.addBoardFrom"
        @reset-all="resetEverything"
      >
        <template #catalogue="{ close }">
          <CardCatalogue :defs="offeredCards" :on-board="onBoard" @add="(def) => { addCard(def); close() }" @close="close" />
        </template>
      </DashboardToolbar>
      <div v-if="view" :class="['flex min-w-0 flex-col', view.wide ? '' : 'max-w-[1072px]', { 'min-h-0 flex-1': fills }]" :data-test="`board-view-${d.board.value.id}`">
        <component :is="view.component" />
      </div>
      <DashboardStackChrome v-if="!view" :board="d.board.value" :defs="defs" :toolbar="!groupOf(d.board.value.id)" />
      <DashboardGrid
        v-if="!view"
        ref="grid"
        :board="d.board.value"
        :defs="defs"
        :arrange="d.arrange.value"
        :pinned="d.pinned"
        :tab="d.tab.value"
        @edit="d.editOpen"
        @open-tab="d.openTab"
        @add-tab="d.addTab"
        @remove="removeCard"
        @pin="d.pin"
      />
    </template>
  </div>
</template>

<style scoped>
/* The name of the board in the top strip: it reads as a title and opens the phone's own picker. */
.strip-boards { @apply max-w-[60%] flex-initial truncate border-transparent bg-transparent px-1 font-sans text-[length:var(--text-body)] font-semibold; field-sizing: content; }
</style>
