<script setup lang="ts">
import { reactive, useId } from "vue"
import BaseButton from "../common/buttons/BaseButton.vue"
import BaseToggle from "../common/buttons/BaseToggle.vue"
import FormField from "../common/forms/FormField.vue"
import { PLACE_EDIT_CANCEL, PLACE_EDIT_DONE, PLACE_FAVOURITE, PLACE_GROUP, PLACE_GROUP_HINT, PLACE_NAME, PLACE_NOTE } from "../../constants/places"
import type { PinWords, PlacesPin } from "../../types/places"

// What the owner writes about a saved place: its name, a note, a group of their own and whether it is a favourite.
const props = defineProps<{ pin: PlacesPin; groups: string[]; busy: boolean }>()
const emit = defineEmits<{ save: [words: PinWords]; cancel: [] }>()

const words = reactive<PinWords>({ name: props.pin.name, note: props.pin.note ?? "", group: props.pin.group ?? "", favourite: props.pin.favourite === true })
const listId = useId()
</script>

<template>
  <form class="flex flex-col gap-2.5 rounded-[var(--radius-sm)] bg-surface-raised p-2.5" data-test="place-words" @submit.prevent="emit('save', { ...words, name: words.name.trim() })">
    <FormField :label="PLACE_NAME"><template #default="{ id }"><input :id="id" v-model="words.name" type="text" maxlength="80" required class="form-control" /></template></FormField>
    <FormField :label="PLACE_NOTE"><template #default="{ id }"><textarea :id="id" v-model="words.note" rows="2" maxlength="500" class="form-control" /></template></FormField>
    <FormField :label="PLACE_GROUP">
      <template #default="{ id }">
        <input :id="id" v-model="words.group" type="text" maxlength="40" :list="listId" :placeholder="PLACE_GROUP_HINT" class="form-control" />
        <datalist :id="listId"><option v-for="g in groups" :key="g" :value="g" /></datalist>
      </template>
    </FormField>
    <BaseToggle v-model="words.favourite" :label="PLACE_FAVOURITE" />
    <div class="flex gap-1.5">
      <BaseButton type="submit" size="sm" :disabled="busy || !words.name.trim()">{{ PLACE_EDIT_DONE }}</BaseButton>
      <BaseButton size="sm" variant="ghost" @click="emit('cancel')">{{ PLACE_EDIT_CANCEL }}</BaseButton>
    </div>
  </form>
</template>
