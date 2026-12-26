<script setup lang="ts">
import { useRouter } from "vue-router"
import Callout from "../common/feedback/Callout.vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import DeviceLink from "./DeviceLink.vue"
import { useNetauditViewMode } from "../../composables/netaudit/useNetauditViewMode"
import { SCAN_TIME_ANCHOR } from "../../constants/netaudit"
import { toNetwork } from "../../router/routes"
import { unscannedSentence } from "../../utils/netaudit/friendly"

// A scan that ran out of time on a device knows nothing about its ports, which is not the same as none being open.
// `hasEarlier` is true when there are findings from a scan before, which are kept. The time allowed per device lives
// in the Advanced settings, so the button switches to Advanced and goes straight to it.
const props = defineProps<{ devices: readonly string[]; hasEarlier: boolean }>()
// "Scan it again" scans the one device that ran out of time; with several, the whole audit runs again.
const emit = defineEmits<{ (e: "rescan", device?: string): void }>()

const router = useRouter()
const view = useNetauditViewMode()

const scanAgain = () => emit("rescan", props.devices.length === 1 ? props.devices[0] : undefined)

function allowMoreTime() {
  view.set("advanced")
  void router.push(toNetwork("settings", `#${SCAN_TIME_ANCHOR}`))
}
</script>

<template>
  <Callout v-if="devices.length" tone="warning" :title="unscannedSentence(devices.length)">
    <span class="inline-flex flex-wrap gap-x-3"><DeviceLink v-for="d in devices" :key="d" :device="d" any /></span> ran out of time, even after a second try. Their ports are unknown, not "none".<template v-if="hasEarlier"> Their earlier findings are kept.</template>
    <template #actions>
      <BaseButton variant="secondary" size="sm" @click="scanAgain">Scan it again</BaseButton>
      <BaseButton variant="secondary" size="sm" @click="allowMoreTime">Allow more time</BaseButton>
    </template>
  </Callout>
</template>
