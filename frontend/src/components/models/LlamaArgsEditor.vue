<script setup lang="ts">
import { computed, ref, watch } from "vue";
import BaseButton from "../common/buttons/BaseButton.vue";
import MicroLabel from "../common/display/MicroLabel.vue";
import InfoTip from "../common/display/InfoTip.vue";
import Callout from "../common/feedback/Callout.vue";
import FormField from "../common/forms/FormField.vue";
import SearchInput from "../common/forms/SearchInput.vue";
import Disclosure from "../common/layout/Disclosure.vue";
import LlamaArgValue from "./LlamaArgValue.vue";
import {
  COMMON_FIELDS, argProblems, argValue, formatArgs, optionDefault, optionOf, otherArgs, parseArgs, preferredFlag, removeArg, searchOptions, setArgValue, setArgValues,
} from "../../domain/llamaArgs";
import type { EngineInfo, LlamaCommonField } from "../../types/llama";

// The arguments of llama-server: the ones most models need as fields, any other as a row, and all of them as text to paste into. The list of
// strings is the only copy, so an argument this page knows nothing about keeps its place. What the installed version would refuse is named,
// with a way to put it right; nothing is changed unasked.

const props = defineProps<{ modelValue: string[]; engine: EngineInfo | null }>();
const emit = defineEmits<{ (e: "update:modelValue", args: string[]): void }>();

const SERVER_DECIDES = "llama-server decides";
const update = (args: string[]) => emit("update:modelValue", args);

const options = computed(() => props.engine?.options ?? []);
const problems = computed(() => argProblems(props.modelValue, options.value));
// A field the installed version has no argument for is left out, unless it is set.
const fields = computed(() => COMMON_FIELDS.filter((f) => !options.value.length || !!fieldOption(f) || props.modelValue.some((a) => f.flags.includes(a))));
const fieldOption = (f: LlamaCommonField) => f.flags.map((flag) => optionOf(options.value, flag)).find(Boolean);
const fieldDefault = (f: LlamaCommonField) => {
  const option = fieldOption(f);
  return (option && optionDefault(option)) || SERVER_DECIDES;
};

const rows = computed(() => otherArgs(props.modelValue, fields.value).map(({ index, arg }) => ({ index, arg, option: optionOf(options.value, arg.flag) })));

const search = ref("");
const found = computed(() => searchOptions(options.value, search.value, props.modelValue, fields.value));
function add(flag: string) {
  update([...props.modelValue, flag]);
  search.value = "";
}

// The text is rewritten only when the arguments changed elsewhere, so nothing moves under the cursor.
const textOpen = ref(false);
const text = ref(formatArgs(props.modelValue));
const sameArgs = (a: readonly string[], b: readonly string[]) => a.length === b.length && a.every((v, i) => v === b[i]);
watch(() => props.modelValue, (args) => {
  if (!sameArgs(parseArgs(text.value), args)) text.value = formatArgs(args);
});
function typeText(value: string) {
  text.value = value;
  update(parseArgs(value));
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-4" data-test="llama-args">
    <div v-if="problems.length" role="status" class="flex flex-col gap-2">
      <Callout v-for="p in problems" :key="p.key" tone="warning" :title="p.message">
        <template v-if="p.fix" #actions>
          <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" @click="update(p.fix.args)">{{ p.fix.label }}</BaseButton>
        </template>
      </Callout>
    </div>

    <div class="arg-grid">
      <FormField v-for="f in fields" :key="f.label" :label="f.label" :hint="f.hint">
        <template #default="{ id, describedBy }">
          <LlamaArgValue
            :id="id"
            :described-by="describedBy"
            :model-value="argValue(modelValue, f.flags)"
            :choices="fieldOption(f)?.choices"
            :fallback="fieldDefault(f)"
            @update:model-value="update(setArgValue(modelValue, f.flags, $event))"
          />
        </template>
      </FormField>
    </div>

    <div v-if="rows.length" class="flex flex-col gap-2">
      <MicroLabel>Other arguments</MicroLabel>
      <ul class="m-0 flex list-none flex-col divide-y divide-hairline border border-hairline p-0">
        <li v-for="row in rows" :key="`${row.index}:${row.arg.flag}`" class="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 px-3 py-1.5 sm:grid-cols-[minmax(0,2fr)_minmax(0,3fr)_auto]">
          <span class="flex min-w-0 items-center gap-1">
            <span class="min-w-0 break-all font-mono text-[length:var(--text-small)] text-primary">{{ row.arg.flag || row.arg.values.join(" ") }}</span>
            <InfoTip v-if="row.option?.help" :text="row.option.help" :label="`What ${row.arg.flag} does`" />
          </span>
          <span class="min-w-0 max-sm:order-last max-sm:col-span-2">
            <input
              v-if="row.arg.values.length > 1 && row.arg.flag"
              :value="formatArgs(row.arg.values)"
              :aria-label="`Values of ${row.arg.flag}`"
              type="text"
              class="form-control w-full font-mono"
              spellcheck="false"
              autocomplete="off"
              @change="update(setArgValues(modelValue, row.index, parseArgs(($event.target as HTMLInputElement).value)))"
            />
            <LlamaArgValue
              v-else-if="row.arg.flag && (row.option?.value || row.arg.values.length)"
              :label="`Value of ${row.arg.flag}`"
              :model-value="row.arg.values[0] ?? ''"
              :choices="row.option?.choices"
              :fallback="row.option?.value ?? ''"
              @update:model-value="update(setArgValues(modelValue, row.index, $event ? [$event] : []))"
            />
            <span v-else-if="row.arg.flag" class="text-[length:var(--text-small)] text-faint max-sm:hidden">No value needed</span>
          </span>
          <BaseButton variant="ghost" size="sm" icon="trash" icon-only class-name="max-sm:!h-11 max-sm:!w-11" :label="`Remove ${row.arg.flag || row.arg.values.join(' ')}`" @click="update(removeArg(modelValue, row.index))" />
        </li>
      </ul>
    </div>

    <div v-if="options.length" class="flex flex-col gap-2">
      <SearchInput v-model="search" label="Add another argument" placeholder="Add another argument: a name or what it does" touch @keydown.enter.prevent />
      <ul v-if="found.length" class="m-0 flex list-none flex-col divide-y divide-hairline border border-hairline p-0" data-test="found-options">
        <li v-for="o in found" :key="o.flags[0]">
          <button type="button" class="flex min-h-11 w-full min-w-0 flex-col gap-0.5 px-3 py-2 text-left hover:bg-surface-hover focus-visible:outline-none focus-visible:ring-2" @click="add(preferredFlag(o))">
            <span class="break-all font-mono text-[length:var(--text-small)] text-primary">{{ preferredFlag(o) }} <span class="text-faint">{{ o.value }}</span></span>
            <span class="line-clamp-2 text-[length:var(--text-small)] text-muted">{{ o.help }}</span>
          </button>
        </li>
      </ul>
      <p v-else-if="search.trim()" class="m-0 text-[length:var(--text-small)] text-muted">No other argument of the installed llama-server matches “{{ search.trim() }}”.</p>
    </div>
    <p v-else-if="engine?.error" class="m-0 break-words text-[length:var(--text-small)] text-muted" data-test="no-options">
      The arguments cannot be checked, because llama-server did not list the ones it takes: {{ engine.error }}
    </p>

    <Disclosure v-model:open="textOpen" title="As text" summary="Paste or edit all of them at once" quiet>
      <FormField label="All arguments" hint="As you would type them after llama-server. Put quotes around a value with spaces.">
        <template #default="{ id, describedBy }">
          <textarea :id="id" :value="text" :aria-describedby="describedBy" rows="6" class="form-control font-mono" placeholder="--ctx-size 8192" spellcheck="false" autocomplete="off" @input="typeText(($event.target as HTMLTextAreaElement).value)"></textarea>
        </template>
      </FormField>
    </Disclosure>
  </div>
</template>

<style scoped lang="postcss">
.arg-grid {
  @apply grid grid-cols-[repeat(auto-fill,minmax(min(100%,140px),1fr))] items-end gap-x-3 gap-y-4 sm:grid-cols-[repeat(auto-fill,minmax(180px,1fr))] sm:gap-4;
}
</style>
