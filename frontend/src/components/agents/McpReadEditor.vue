<script setup lang="ts">
import { computed, ref } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import FormField from "../common/forms/FormField.vue"
import SourceTestResult from "./SourceTestResult.vue"
import { labelOf } from "../../domain/sources"
import { unitOf } from "../../domain/answerExplorer"
import { argsTemplate, readOfForm } from "../../domain/mcpReads"
import {
  MCP_READ_ABOUT, MCP_READ_ARGS, MCP_READ_ARGS_BAD, MCP_READ_ARGS_HINT, MCP_READ_CANCEL, MCP_READ_FIELDS_LABEL, MCP_READ_FIELDS_NONE, MCP_READ_MAX_FIELDS, MCP_READ_NAME, MCP_READ_PARAMS, MCP_READ_PARAM_REQUIRED,
  MCP_READ_NAME_BAD, MCP_READ_SAVE, MCP_READ_TEST, MCP_READ_TOOL, MCP_READ_TOOL_BAD,
} from "../../constants/mcp"
import { SOURCE_UNIT_HINT } from "../../constants/panels"
import type { McpReadForm, McpTool } from "../../types/mcp"
import type { SourceTestAnswer } from "../../types/panels"

// One read of an MCP server being saved for scripts: the tool, the arguments it is always called with, a Test that runs the call once and shows what a
// script would be given, and the values picked from that answer (a click on a value picks it). Nothing here calls anything: the page does, on Test and Save.
const props = defineProps<{ modelValue: McpReadForm; tools: McpTool[]; testing: boolean; saving: boolean; test: SourceTestAnswer | null; others: string[] }>()
const emit = defineEmits<{ (e: "update:modelValue", form: McpReadForm): void; (e: "test"): void; (e: "save"): void; (e: "cancel"): void }>()

const set = <K extends keyof McpReadForm>(key: K, value: McpReadForm[K]) => emit("update:modelValue", { ...props.modelValue, [key]: value })
const name = computed({ get: () => props.modelValue.name, set: (v: string) => set("name", v) })
// Choosing a tool shows the arguments it takes and, when the box is still empty, starts it with the required ones (never over what the owner typed).
const tool = computed({
  get: () => props.modelValue.tool,
  set: (v: string) => {
    const empty = props.modelValue.argsText.trim() === ""
    emit("update:modelValue", { ...props.modelValue, tool: v, ...(empty ? { argsText: argsTemplate(props.tools.find((t) => t.name === v)?.params) } : {}) })
  },
})
const params = computed(() => props.tools.find((t) => t.name === props.modelValue.tool)?.params ?? [])
const argsText = computed({ get: () => props.modelValue.argsText, set: (v: string) => set("argsText", v) })
const about = computed({ get: () => props.modelValue.about, set: (v: string) => set("about", v) })
const offered = computed(() => props.tools.filter((t) => !t.disabled && t.name !== "guide"))

const triedProblem = computed(() => {
  const got = readOfForm(props.modelValue, false)
  return "problem" in got ? got.problem : null
})
const savedProblem = computed(() => {
  const got = readOfForm(props.modelValue)
  return "problem" in got ? got.problem : null
})
const taken = computed(() => props.others.includes(props.modelValue.name.trim()))
const touched = ref(false)
const errors = computed(() => ({
  name: touched.value && (savedProblem.value === "name" || taken.value) ? (taken.value ? "A read with that name is already saved." : MCP_READ_NAME_BAD) : undefined,
  tool: touched.value && triedProblem.value === "tool" ? MCP_READ_TOOL_BAD : undefined,
  args: triedProblem.value === "args" ? MCP_READ_ARGS_BAD : undefined,
}))
const picked = computed(() => props.modelValue.fields.map((f) => f.path))
const testable = computed(() => triedProblem.value === null && !props.testing)
const savable = computed(() => savedProblem.value === null && !taken.value && !props.saving)

function save() {
  touched.value = true
  if (savable.value) emit("save")
}
function pick(p: string) {
  if (picked.value.includes(p) || props.modelValue.fields.length >= MCP_READ_MAX_FIELDS) return
  set("fields", [...props.modelValue.fields, { label: labelOf(p), path: p, unit: unitOf(p) }])
}
const unpick = (p: string) => set("fields", props.modelValue.fields.filter((f) => f.path !== p))
function setField(i: number, key: "label" | "unit", value: string) {
  set("fields", props.modelValue.fields.map((f, j) => (j === i ? { ...f, [key]: value } : f)))
}
</script>

<template>
  <form class="flex flex-col gap-3" data-test="mcp-read-editor" @submit.prevent="save">
    <div class="grid gap-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <FormField :label="MCP_READ_NAME" :error="errors.name">
        <template #default="{ id, describedBy }"><input :id="id" v-model="name" type="text" class="form-control font-mono" placeholder="integrations" autocomplete="off" spellcheck="false" :aria-describedby="describedBy" :aria-invalid="errors.name ? 'true' : undefined" data-test="mcp-read-name" /></template>
      </FormField>
      <FormField :label="MCP_READ_TOOL" :error="errors.tool">
        <template #default="{ id, describedBy }">
          <select :id="id" v-model="tool" class="form-control font-mono" :aria-describedby="describedBy" data-test="mcp-read-tool">
            <option value="" disabled>{{ MCP_READ_TOOL_BAD }}</option>
            <option v-for="t in offered" :key="t.name" :value="t.name">{{ t.name }}</option>
          </select>
        </template>
      </FormField>
    </div>
    <ul v-if="params.length" class="m-0 flex list-none flex-col gap-0.5 p-0 text-[length:var(--text-small)] text-muted" :aria-label="MCP_READ_PARAMS" data-test="mcp-read-params">
      <li v-for="p in params" :key="p.name"><span class="font-mono text-primary">{{ p.name }}</span><span v-if="p.type"> ({{ p.type }}<template v-if="p.required">, {{ MCP_READ_PARAM_REQUIRED }}</template>)</span><template v-else-if="p.required"> ({{ MCP_READ_PARAM_REQUIRED }})</template><span v-if="p.description">: {{ p.description }}</span></li>
    </ul>
    <FormField :label="MCP_READ_ARGS" :hint="MCP_READ_ARGS_HINT" :error="errors.args">
      <template #default="{ id, describedBy }"><textarea :id="id" v-model="argsText" rows="3" class="form-control font-mono text-[length:var(--text-small)]" placeholder='{"metric": "cpu"}' spellcheck="false" autocomplete="off" :aria-describedby="describedBy" :aria-invalid="errors.args ? 'true' : undefined" data-test="mcp-read-args"></textarea></template>
    </FormField>
    <FormField :label="MCP_READ_ABOUT">
      <template #default="{ id, describedBy }"><input :id="id" v-model="about" type="text" class="form-control" maxlength="200" autocomplete="off" :aria-describedby="describedBy" data-test="mcp-read-about" /></template>
    </FormField>

    <div class="flex flex-wrap items-center gap-2">
      <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" :loading="testing" :disabled="!testable" data-test="mcp-read-test" @click="emit('test')">{{ MCP_READ_TEST }}</BaseButton>
    </div>
    <SourceTestResult v-if="test" :test="test" pickable :picked="picked" @pick="pick" @unpick="unpick" />

    <div class="flex flex-col gap-2">
      <span class="text-[length:var(--text-small)] font-medium text-secondary">{{ MCP_READ_FIELDS_LABEL }}</span>
      <p v-if="!modelValue.fields.length" class="m-0 text-[length:var(--text-small)] text-faint" data-test="mcp-read-fields-none">{{ MCP_READ_FIELDS_NONE }}</p>
      <p v-else class="m-0 text-[length:var(--text-micro)] text-faint">{{ SOURCE_UNIT_HINT }}</p>
      <div v-for="(f, i) in modelValue.fields" :key="f.path" class="grid grid-cols-[minmax(0,1fr)_6rem_auto] items-center gap-2" data-test="mcp-read-field">
        <div class="flex min-w-0 flex-col gap-0.5">
          <input :value="f.label" type="text" class="form-control" placeholder="Label" :aria-label="`Label of ${f.path}`" autocomplete="off" @input="setField(i, 'label', ($event.target as HTMLInputElement).value)" />
          <span class="truncate font-mono text-[length:var(--text-micro)] text-faint" :title="f.path">{{ f.path }}</span>
        </div>
        <input :value="f.unit ?? ''" type="text" class="form-control" placeholder="Unit" :aria-label="`Unit of ${f.path}`" autocomplete="off" spellcheck="false" @input="setField(i, 'unit', ($event.target as HTMLInputElement).value)" />
        <BaseButton variant="ghost" size="sm" icon="close" icon-only :label="`Remove ${f.label || f.path}`" @click="unpick(f.path)" />
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-end gap-2">
      <BaseButton variant="ghost" size="sm" class-name="max-sm:!h-11" data-test="mcp-read-cancel" @click="emit('cancel')">{{ MCP_READ_CANCEL }}</BaseButton>
      <BaseButton type="submit" size="sm" class-name="max-sm:!h-11" :loading="saving" :disabled="touched && !savable" data-test="mcp-read-save">{{ MCP_READ_SAVE }}</BaseButton>
    </div>
  </form>
</template>
