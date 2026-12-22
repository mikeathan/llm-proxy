<script setup lang="ts">
import { computed } from "vue";

// The value of one llama-server argument: a list when the program names its choices, else a line of text. Empty means it is not set, and
// shows what applies then.

const props = defineProps<{ modelValue: string; choices?: string[]; fallback: string; id?: string; describedBy?: string; label?: string }>();
defineEmits<{ (e: "update:modelValue", value: string): void }>();

// A value the list does not name stays visible and chosen.
const listed = computed(() => (props.modelValue && !props.choices?.includes(props.modelValue) ? [props.modelValue, ...(props.choices ?? [])] : (props.choices ?? [])));
</script>

<template>
  <select v-if="choices?.length" :id="id" :value="modelValue" :aria-describedby="describedBy" :aria-label="label" class="form-control w-full font-mono" @change="$emit('update:modelValue', ($event.target as HTMLSelectElement).value)">
    <option value="">Default ({{ fallback }})</option>
    <option v-for="c in listed" :key="c" :value="c">{{ c }}</option>
  </select>
  <input
    v-else
    :id="id"
    :value="modelValue"
    :aria-describedby="describedBy"
    :aria-label="label"
    :placeholder="fallback"
    type="text"
    class="form-control w-full font-mono"
    spellcheck="false"
    autocomplete="off"
    @input="$emit('update:modelValue', ($event.target as HTMLInputElement).value)"
  />
</template>
