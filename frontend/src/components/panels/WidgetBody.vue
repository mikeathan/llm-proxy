<script setup lang="ts">
import { computed, inject, ref, watch } from "vue"
import LoadingState from "../common/feedback/LoadingState.vue"
import WidgetAllow from "./WidgetAllow.vue"
import WidgetFrame from "./WidgetFrame.vue"
import { DASHBOARD_CARD_VISIBLE } from "../../constants/dashboard"
import { WIDGET_LOADING, WIDGET_UNREADABLE } from "../../constants/widgets"
import { WidgetsService } from "../../services/agents/widgetsService"
import { errorMessage } from "../../utils/errors"
import { useWidgetAllowance } from "../../composables/panels/useWidgetAllowance"
import { useWidgetMemory } from "../../composables/panels/useWidgetMemory"
import type { PanelDef, PieceView } from "../../types/panels"

// A saved widget, by the id of its code. On a dashboard it starts when its card is first on screen, so a board of widgets does not start them all at once;
// from then on it stays, because leaving it would lose what the owner typed in it. With `panel`, the saved panel it is, the owner may allow it its readings where the browser cannot keep it closed.
// `keepAs` is the panel id under which this browser keeps what the widget saves (ADR-0161); only a widget with no readings has that.
const props = defineProps<{ widget: string; title: string; readings?: PieceView[]; panel?: PanelDef | null; keepAs?: string }>()
const { isAllowed } = useWidgetAllowance()
const allowed = computed(() => !!props.panel && props.panel.widget === props.widget && isAllowed(props.panel))
const { recall, remember } = useWidgetMemory()
const visible = inject(DASHBOARD_CARD_VISIBLE, ref(true))
const started = ref(visible.value)
const code = ref("")
const problem = ref("")
const frame = ref<InstanceType<typeof WidgetFrame> | null>(null)

watch(visible, (now) => { if (now) started.value = true })
watch([() => props.widget, started], async ([id, on]) => {
  if (!on) return
  problem.value = ""
  try {
    const answer = await WidgetsService.code(id)
    if (id === props.widget) code.value = answer.code
  } catch (e) {
    if (id !== props.widget) return
    code.value = ""
    problem.value = errorMessage(e, WIDGET_UNREADABLE)
  }
}, { immediate: true })
defineExpose({ restart: () => frame.value?.restart() })
</script>

<template>
  <p v-if="problem" class="m-0 break-words text-state-error" role="alert" data-test="widget-unreadable">{{ problem }}</p>
  <WidgetFrame v-else-if="code" ref="frame" :code="code" :title="title" :readings="readings" :allowed="allowed" :memory="keepAs ? recall(keepAs) : undefined" @memory="keepAs && remember(keepAs, $event)">
    <template v-if="panel" #open><WidgetAllow :panel="panel" /></template>
  </WidgetFrame>
  <LoadingState v-else :label="WIDGET_LOADING" :rows="2" />
</template>
