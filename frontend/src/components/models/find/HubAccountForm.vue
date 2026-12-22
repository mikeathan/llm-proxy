<script setup lang="ts">
import { computed, ref } from "vue";
import BaseButton from "../../common/buttons/BaseButton.vue";
import FormField from "../../common/forms/FormField.vue";
import { useHubAccount } from "../../../composables/models/useHubAccount";
import { useConfirm } from "../../../composables/ui/useConfirm";
import { useToast } from "../../../composables/useToast";

// Connecting a Hugging Face account, for models shared only with people who accepted their terms. The token is tried first and kept
// encrypted on the server; it is never shown again.
const emit = defineEmits<{ (e: "changed"): void }>();

const TOKENS_PAGE = "https://huggingface.co/settings/tokens/new?tokenType=read";
const { account, saving, error, connect, disconnect } = useHubAccount();
const { confirm } = useConfirm();
const toast = useToast();
const token = ref("");
const signedIn = computed(() => !!account.value?.connected && !account.value.refused);

async function save() {
  if (!token.value.trim() || !(await connect(token.value))) return;
  token.value = "";
  toast.success(account.value?.name ? `Connected as ${account.value.name}` : "Hugging Face account connected");
  emit("changed");
}

async function remove() {
  const ok = await confirm({
    title: "Disconnect your Hugging Face account?",
    message: "The token is deleted here. Models you have already downloaded keep working.",
    type: "warning",
    confirmText: "Disconnect",
    cancelText: "Keep it",
  });
  if (ok && (await disconnect())) emit("changed");
}
</script>

<template>
  <div class="flex flex-col gap-3 rounded-[var(--radius-md)] border border-hairline bg-surface p-4" data-test="hub-account">
    <template v-if="signedIn">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="m-0 text-secondary">Connected to Hugging Face{{ account?.name ? " as " : "" }}<strong v-if="account?.name" class="text-primary">{{ account.name }}</strong></p>
        <BaseButton variant="secondary" size="sm" class-name="max-sm:!h-11" :disabled="saving" @click="remove">Disconnect</BaseButton>
      </div>
      <p v-if="error" role="alert" class="m-0 text-[length:var(--text-small)] text-state-error">{{ error }}</p>
    </template>
    <form v-else class="flex flex-col gap-3" @submit.prevent="save">
      <p v-if="account?.refused" role="alert" class="m-0 text-state-error">Hugging Face does not accept the saved token any more. Paste a new one.</p>
      <p class="m-0 text-[length:var(--text-small)] text-secondary">
        Some publishers share a model only with people who accepted its terms.
        <a :href="TOKENS_PAGE" target="_blank" rel="noopener noreferrer" class="text-accent-info-text hover:underline">Create a “Read” token on Hugging Face<span class="sr-only"> (opens in a new tab)</span></a>
        and paste it here. It is kept encrypted and sent only to Hugging Face.
      </p>
      <FormField label="Access token" :error="error">
        <template #default="{ id, describedBy }">
          <div class="flex flex-wrap items-center gap-2">
            <input :id="id" v-model="token" type="password" autocomplete="off" spellcheck="false" placeholder="hf_…" :aria-describedby="describedBy" class="form-control min-w-0 flex-1 font-mono" />
            <BaseButton type="submit" size="sm" class-name="max-sm:!h-11" :loading="saving" :disabled="saving || !token.trim()">Connect</BaseButton>
          </div>
        </template>
      </FormField>
    </form>
  </div>
</template>
