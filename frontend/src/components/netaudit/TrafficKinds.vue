<script setup lang="ts">
import { computed } from "vue"
import ShareBar from "../common/display/ShareBar.vue"
import { dataColour } from "../../constants/dataColours"
import { kindShares } from "../../utils/netaudit/traffic"
import { formatBytes } from "../../utils/format/formatters"
import { TRAFFIC_KINDS_LABEL } from "../../constants/netaudit"
import type { HostTraffic } from "../../types/netaudit"

// What the traffic was, by kind: one bar cut by each kind's share of everything counted, and the kinds named below in the same hues. It is the short answer; the conversations behind it are under
// Advanced. The bar is decoration for the numbers, which carry the meaning.
const props = defineProps<{ traffic: HostTraffic }>()
const shares = computed(() => kindShares(props.traffic.kinds))
const parts = computed(() => shares.value.map((k, i) => ({ id: k.kind, label: k.label, value: k.bytes, colour: i })))
</script>

<template>
  <div class="flex flex-col gap-2">
    <ShareBar :parts="parts" />
    <ul class="m-0 flex list-none flex-col gap-1 p-0" :aria-label="TRAFFIC_KINDS_LABEL" data-test="kinds-bars">
      <li v-for="(k, i) in shares" :key="k.kind" class="flex flex-wrap items-center gap-x-2" data-test="kinds-bar">
        <span aria-hidden="true" :class="['h-2.5 w-2.5 flex-none rounded-full', dataColour(i).fill]"></span>
        <span class="text-secondary">{{ k.label }}</span>
        <span class="ml-auto text-[length:var(--text-small)] tabular-nums text-muted">{{ k.percent < 1 ? "under 1" : k.percent }}% · {{ formatBytes(k.bytes) }}</span>
      </li>
    </ul>
  </div>
</template>
