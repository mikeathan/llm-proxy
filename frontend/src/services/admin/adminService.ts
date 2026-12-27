import { API_ENDPOINTS } from '../../constants/api'
import { PRODUCT_NAME } from '../../config/brand'
import type { EngineInfo } from '../../types/llama'
import type {
  AdminState,
  APIKeyItem,
  GlobalConfig,
  HostSettings,
  ProcessListResponse,
  ProcessKillResponse,
  TerminalSessionView,
  WebhookInfo, WebhookCreated,
  WeatherPlace,
  WeatherReading,
  WeatherTestResult,
} from '../../types/admin'
import type { SavedKeysStatus } from '../../types/savedKeys'
import type { BackupSummary, PendingRestore, StorageReport } from '../../types/storage'
import type { DownloadedFile } from '../../types/api'
import type { Model, ProviderManifest, ProviderModelInfo } from '../../types/model'
import { apiFetch, get, post, put, del, postFile, postForFile } from '../httpClient'

// A backend that asks to sign in again is up: the reload after a restart takes the person to sign-in.
const HTTP_UNAUTHORIZED = 401
const BACKUP_FALLBACK_NAME = `${PRODUCT_NAME}-backup.tar.gz`

export const AdminApiService = {
  fetchVersion: (): Promise<{ version?: string; commit?: string; build_date?: string }> =>
    get(API_ENDPOINTS.version),

  fetchState: (): Promise<AdminState> =>
    get<AdminState>(`${API_ENDPOINTS.state}?available=1`),

  startModel: (name: string): Promise<void> =>
    post<void>(API_ENDPOINTS.start, { name }),

  stopModel: (): Promise<void> =>
    post<void>(API_ENDPOINTS.stop),

  /** What the configured llama-server is and which arguments it takes. */
  fetchEngine: (): Promise<EngineInfo> =>
    get<EngineInfo>(API_ENDPOINTS.engine),

  addModel: (payload: Partial<Model>): Promise<Model> =>
    post<Model>(API_ENDPOINTS.models, payload),

  updateModel: (payload: Partial<Model>): Promise<Model> =>
    put<Model>(API_ENDPOINTS.models, payload),

  removeModel: (name: string): Promise<void> =>
    del(`${API_ENDPOINTS.models}?name=${encodeURIComponent(name)}`),

  removeAllModels: (provider: string): Promise<void> =>
    del(`${API_ENDPOINTS.modelsAll}?provider=${encodeURIComponent(provider)}`),

  updateConfig: (payload: Partial<GlobalConfig>): Promise<void> =>
    put<void>(API_ENDPOINTS.config, payload),
  
  fetchProviderModels: (provider: string, apiKeyName?: string): Promise<ProviderModelInfo[]> =>
    get<ProviderModelInfo[]>(`${API_ENDPOINTS.providerModels}?${new URLSearchParams({ provider, ...(apiKeyName ? { api_key_name: apiKeyName } : {}) })}`),

  savedKeysStatus: (): Promise<SavedKeysStatus> =>
    get<SavedKeysStatus>(API_ENDPOINTS.secretsStatus),

  // Sets an unreadable store aside and starts an empty one; the answer is the new status.
  startSavedKeysAgain: (): Promise<SavedKeysStatus> =>
    post<SavedKeysStatus>(API_ENDPOINTS.secretsStartAgain),

  fetchProviderManifests: (): Promise<ProviderManifest[]> =>
    get<ProviderManifest[]>(API_ENDPOINTS.providerManifests),

  testConnection: (provider: string, apiKey?: string, apiKeyName?: string, baseURL?: string): Promise<{ status: string; message: string }> =>
    post<{ status: string; message: string }>(API_ENDPOINTS.testConnection, { provider, api_key: apiKey ?? '', api_key_name: apiKeyName ?? '', base_url: baseURL ?? '' }),

  fetchProviderKeys: (provider: string): Promise<APIKeyItem[]> =>
    get<APIKeyItem[]>(`${API_ENDPOINTS.secretsKeys}?provider=${encodeURIComponent(provider)}`),

  saveProviderKeys: (provider: string, keys: APIKeyItem[]): Promise<APIKeyItem[]> =>
    put<APIKeyItem[]>(`${API_ENDPOINTS.secretsKeys}?provider=${encodeURIComponent(provider)}`, keys),

  deleteProviderKey: (provider: string, keyId: string): Promise<void> =>
    del(`${API_ENDPOINTS.secretsKeys}?provider=${encodeURIComponent(provider)}&key_id=${encodeURIComponent(keyId)}`),

  deleteAllProviderKeys: (provider: string): Promise<APIKeyItem[]> =>
    del<APIKeyItem[]>(`${API_ENDPOINTS.secretsKeys}?provider=${encodeURIComponent(provider)}`),

  fetchToolSecret: (category: string, provider: string): Promise<string> =>
    get<{ secret: string }>(`${API_ENDPOINTS.secretsTools}?category=${encodeURIComponent(category)}&provider=${encodeURIComponent(provider)}`)
      .then(r => r.secret),

  saveToolSecret: (category: string, provider: string, secret: string): Promise<string> =>
    put<{ secret: string }>(`${API_ENDPOINTS.secretsTools}?category=${encodeURIComponent(category)}&provider=${encodeURIComponent(provider)}`, { secret })
      .then(r => r.secret),

  deleteToolSecret: (category: string, provider: string): Promise<string> =>
    del<{ secret: string }>(`${API_ENDPOINTS.secretsTools}?category=${encodeURIComponent(category)}&provider=${encodeURIComponent(provider)}`)
      .then(r => r.secret),

  // Settings · Weather: places for what was typed (sent to Open-Meteo's place search only), and a fresh read of the saved setup.
  weatherSearch: (text: string): Promise<WeatherPlace[]> =>
    get<{ places: WeatherPlace[] }>(`${API_ENDPOINTS.weatherSearch}?q=${encodeURIComponent(text)}`).then((r) => r.places),

  weatherTest: (): Promise<WeatherTestResult> => post<WeatherTestResult>(API_ENDPOINTS.weatherTest, {}),
  // The Weather card: the saved place's forecast from the service's cache (never a forced fetch), or why there is none.
  weather: (): Promise<WeatherReading> => get<WeatherReading>(API_ENDPOINTS.weather),

  // Sends the fixed test message through a saved email connector (needs the passphrase again).
  testConnector: (name: string): Promise<{ status: string }> => post<{ status: string }>(API_ENDPOINTS.connectorTest(name), {}),

  createConnectorWebhook: (name: string, url: string): Promise<WebhookCreated> =>
    post<WebhookCreated>(API_ENDPOINTS.connectorWebhook(name), { action: 'create', url }),

  verifyConnectorWebhook: (name: string): Promise<WebhookInfo> =>
    post<WebhookInfo>(API_ENDPOINTS.connectorWebhook(name), { action: 'verify' }),

  deleteConnectorWebhook: (name: string): Promise<{ status: string }> =>
    post<{ status: string }>(API_ENDPOINTS.connectorWebhook(name), { action: 'delete' }),

  restartSystem: (): Promise<void> =>
    post<void>(API_ENDPOINTS.restart),

  /** True while the backend answers: healthy, or up and asking to sign in again (401). False while it is down or unhealthy. */
  probeHealth: async (): Promise<boolean> => {
    try {
      const res = await apiFetch(API_ENDPOINTS.health, { cache: 'no-store' })
      return res.ok || res.status === HTTP_UNAUTHORIZED
    } catch {
      return false
    }
  },

  factoryReset: (): Promise<{ key_regenerated: boolean; key_externally_managed: boolean }> =>
    post<{ key_regenerated: boolean; key_externally_managed: boolean }>(API_ENDPOINTS.factoryReset),

  clearRuntimeData: (): Promise<void> =>
    post<void>(API_ENDPOINTS.clearRuntimeData),
  storage: (): Promise<StorageReport> =>
    get<StorageReport>(API_ENDPOINTS.storage),

  /** A backup of the data folder, as a file to save. Needs the passphrase again. */
  downloadBackup: (): Promise<DownloadedFile> =>
    postForFile(API_ENDPOINTS.backup, BACKUP_FALLBACK_NAME),

  /** Uploads a backup; the server checks it and puts it in place at the next start. Needs the passphrase again. */
  stageRestore: (file: Blob): Promise<BackupSummary> =>
    postFile<BackupSummary>(API_ENDPOINTS.restore, file),

  pendingRestore: (): Promise<PendingRestore> =>
    get<PendingRestore>(API_ENDPOINTS.restore),

  cancelRestore: (): Promise<void> =>
    del<void>(API_ENDPOINTS.restore),

  wipeout: (): Promise<{ root_dir: string; workspaces_dir: string }> =>
    post<{ root_dir: string; workspaces_dir: string }>(API_ENDPOINTS.wipeout),
    
  fetchHostSettings: (): Promise<HostSettings> =>
    get<HostSettings>(API_ENDPOINTS.hostSettings),

  updateHostSettings: (payload: HostSettings): Promise<HostSettings> =>
    put<HostSettings>(API_ENDPOINTS.hostSettings, payload),

  resetTerminalSession: (workspaceID: string): Promise<void> =>
    post<void>(`${API_ENDPOINTS.terminalReset}?workspaceID=${encodeURIComponent(workspaceID)}`),

  fetchTerminalSessions: (): Promise<TerminalSessionView[]> =>
    get<TerminalSessionView[]>(API_ENDPOINTS.terminalSessions),

  fetchProcesses: (): Promise<ProcessListResponse> =>
    get<ProcessListResponse>(API_ENDPOINTS.processes),

  stopProcess: (pid: number): Promise<ProcessKillResponse> =>
    post<ProcessKillResponse>(`${API_ENDPOINTS.processes}/${pid}/stop`),
}
