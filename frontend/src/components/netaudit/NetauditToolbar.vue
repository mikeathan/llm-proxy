<script setup lang="ts">
import BaseButton from "../common/buttons/BaseButton.vue"
import DetailToggle from "./DetailToggle.vue"
import { useNetauditHelp } from "../../composables/netaudit/useNetauditHelp"
import { HELP_LABEL } from "../../constants/netaudit"

// Top right of a network screen: technical detail on or off (remembered, shared by all the screens) and Help, as two icon buttons, so on a phone they fit
// beside the sub-tabs or the page title. The first shows only where something on the screen changes with it (`detail`); Help stays.
withDefaults(defineProps<{ detail?: boolean }>(), { detail: true })
const help = useNetauditHelp()
</script>

<template>
  <div class="flex flex-none flex-nowrap items-center justify-end">
    <DetailToggle v-if="detail" />
    <BaseButton variant="ghost" size="lg" icon="help" icon-only :label="HELP_LABEL" data-test="help-button" @click="help.show()" />
  </div>
</template>
