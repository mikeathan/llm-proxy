<script setup lang="ts">
import { computed } from "vue"
import StatusTag from "../common/display/StatusTag.vue"
import AnswerTree from "./AnswerTree.vue"
import SourceUntrusted from "./SourceUntrusted.vue"
import TrustFindings from "./TrustFindings.vue"
import { SOURCE_PICK_HINT, SOURCE_SAMPLE, SOURCE_TEST_OK } from "../../constants/panels"
import type { SourceCertificate, SourceTestAnswer } from "../../types/panels"
import type { StatusState } from "../../types/ui"

// What one test of a read gave: the values it picked out (or why it could not read, or a warning when it answered without any of them), and
// the answer. In the form the answer is a tree to pick values from (pickable); elsewhere it is text. All of it is the address's own text.
const props = defineProps<{ test: SourceTestAnswer; pickable?: boolean }>()
const emit = defineEmits<{ pick: [path: string]; trust: [certificate: SourceCertificate] }>()
const show = (v: unknown): string => (typeof v === "string" ? v : JSON.stringify(v))
const tone = computed<StatusState>(() => (!props.test.ok ? "error" : props.test.warning ? "warning" : "success"))
const tag = computed(() => (!props.test.ok ? "Failed" : props.test.warning ? "Check" : "Read"))
const words = computed(() => (!props.test.ok ? props.test.problem : props.test.warning ?? SOURCE_TEST_OK))
const tree = computed(() => props.pickable && props.test.answer !== undefined && props.test.answer !== null)
</script>

<template>
  <div role="status" class="flex flex-col gap-2" data-test="source-test" :data-tone="tone">
    <p class="m-0 flex flex-wrap items-center gap-2 text-[length:var(--text-small)]">
      <StatusTag :state="tone" :label="tag" />
      <span v-if="test.read" class="font-mono text-muted">{{ test.read }}</span>
      <span class="text-secondary break-words">{{ words }}</span>
    </p>
    <SourceUntrusted v-if="test.untrusted" :untrusted="test.untrusted" @trust="emit('trust', $event)" />
    <TrustFindings :findings="test.findings" />
    <dl v-if="test.values?.length" class="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-[length:var(--text-small)]">
      <template v-for="v in test.values" :key="v.label">
        <dt class="text-muted">{{ v.label }}</dt>
        <dd class="m-0 break-words font-mono" :class="v.missing ? 'text-state-error' : 'text-primary'">{{ v.missing ? "not found" : show(v.value) }}<template v-if="v.unit && !v.missing"> {{ v.unit }}</template></dd>
      </template>
    </dl>
    <div v-if="tree" class="flex flex-col gap-1 rounded-[var(--radius-md)] bg-canvas px-3 py-2" data-test="source-pick">
      <p class="m-0 text-[length:var(--text-small)] text-muted">{{ SOURCE_PICK_HINT }}</p>
      <div class="max-h-72 overflow-auto"><AnswerTree :value="test.answer" @pick="emit('pick', $event)" /></div>
    </div>
    <details v-else-if="test.sample" class="rounded-[var(--radius-md)] bg-canvas px-3 py-2">
      <summary class="cursor-pointer text-[length:var(--text-small)] font-medium text-secondary">{{ SOURCE_SAMPLE }}</summary>
      <pre class="m-0 mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words font-mono text-[length:var(--text-small)] text-primary">{{ test.sample }}</pre>
    </details>
  </div>
</template>
