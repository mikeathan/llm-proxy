import { ref, computed } from 'vue'
import { AdminApiService } from '../../services/admin/adminService'
import { useToast } from '../useToast'
import { DEFAULT_CONFIG, reconcileModelRefs } from './useConfig'
import type { AdminState, AgentDefaults } from '../../types/admin'
import type { Model, ProviderModelInfo } from '../../types/model'

const { error: toastError, success: toastSuccess } = useToast()


const state = ref<AdminState | null>(null)
// Why the last catalogue read failed (null after a successful one), so pages
// can show an error instead of loading forever.
const error = ref<string | null>(null)

const activeModel = computed(() => state.value?.active)
const availableModels = computed(() => state.value?.available ?? [])
const models = computed(() => state.value?.models ?? [])
const nextPort = computed(() => state.value?.next_port ?? 9000)
const agentDefaults = computed<AgentDefaults>(() => state.value?.config?.agent_defaults ?? DEFAULT_CONFIG.agent_defaults)

const refresh = async (): Promise<void> => {
  try {
    state.value = await AdminApiService.fetchState()
    error.value = null
    reconcileModelRefs((state.value?.models ?? []).map((m) => m.name))
  } catch (e: any) {
    error.value = e?.message || 'The model catalogue could not be read.'
    console.error('[useModels] fetch state failed:', e.message)
  }
}

const startModel = async (name: string): Promise<void> => {
  try {
    await AdminApiService.startModel(name)
    toastSuccess(`Starting ${name}`)
    await refresh()
  } catch (e: any) {
    console.error(e)
    toastError(`Error starting model: ${e.message}`)
  }
}

const stopModel = async (): Promise<void> => {
  try {
    await AdminApiService.stopModel()
    toastSuccess("Model stopped")
    await refresh()
  } catch (e: any) {
    console.error(e)
    toastError(`Error stopping model: ${e.message}`)
  }
}

// Adding and updating throw when the server refuses, so the editor stays open with what was typed and says why.
const addModel = async (payload: Partial<Model>): Promise<void> => {
  await AdminApiService.addModel(payload)
  toastSuccess(`Model ${payload.name} added`)
  await refresh()
}

const updateModel = async (payload: Partial<Model>): Promise<void> => {
  await AdminApiService.updateModel(payload)
  toastSuccess(`Model ${payload.name} updated`)
  await refresh()
}

const removeModel = async (name: string): Promise<void> => {
  try {
    await AdminApiService.removeModel(name)
    toastSuccess(`Model ${name} removed`)
    await refresh()
  } catch (e: any) {
    console.error(e)
    toastError(`Error removing model: ${e.message}`)
  }
}

const removeAllModels = async (provider: string): Promise<void> => {
  try {
    await AdminApiService.removeAllModels(provider)
    toastSuccess(`All ${provider} models removed`)
    await refresh()
  } catch (e: any) {
    console.error(e)
    toastError(`Error removing all models: ${e.message}`)
  }
}

/** The models a provider lists for a key; throws when it does not answer or refuses the key. */
const fetchProviderModels = async (provider: string, apiKeyName?: string): Promise<ProviderModelInfo[]> =>
  (await AdminApiService.fetchProviderModels(provider, apiKeyName)) || []

export function useModels() {
  return {
    state,
    error,
    models,
    activeModel,
    availableModels,
    nextPort,
    agentDefaults,
    refresh,
    startModel,
    stopModel,
    addModel,
    updateModel,
    removeModel,
    removeAllModels,
    fetchProviderModels,
  }
}
