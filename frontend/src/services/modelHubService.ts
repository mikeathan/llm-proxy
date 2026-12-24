import { API_ENDPOINTS } from '../constants/api'
import { del, get, post, put } from './httpClient'
import type { DownloadedModelFile, DownloadSpeed, HubAccountStatus, HubFound, HubModelDetails, ModelDownload, ModelHubOverview, ModelHubSearch } from '../types/modelHub'

const downloadUrl = (id: string) => `${API_ENDPOINTS.modelHubDownloads}/${encodeURIComponent(id)}`
const listOf = (r: { downloads: ModelDownload[] }) => r.downloads

export const ModelHubService = {
  overview: (): Promise<ModelHubOverview> => get<ModelHubOverview>(API_ENDPOINTS.modelHub),

  search: ({ q, sort, limit, open, kind, size }: ModelHubSearch): Promise<HubFound> =>
    get<HubFound>(`${API_ENDPOINTS.modelHub}/search?${new URLSearchParams({ q, sort, limit: String(limit), ...(open ? { open: 'true' } : {}), ...(kind ? { kind } : {}), ...(size ? { size } : {}) })}`),

  model: (id: string): Promise<HubModelDetails> => get<HubModelDetails>(`${API_ENDPOINTS.modelHub}/model?id=${encodeURIComponent(id)}`),

  downloads: (): Promise<ModelDownload[]> => get<{ downloads: ModelDownload[] }>(API_ENDPOINTS.modelHubDownloads).then(listOf),

  start: (repo: string, choice: string): Promise<ModelDownload> => post<ModelDownload>(API_ENDPOINTS.modelHubDownloads, { repo, choice }),

  pause: (id: string): Promise<ModelDownload[]> => post<{ downloads: ModelDownload[] }>(`${downloadUrl(id)}/pause`).then(listOf),

  resume: (id: string): Promise<ModelDownload> => post<ModelDownload>(`${downloadUrl(id)}/resume`),

  remove: (id: string): Promise<ModelDownload[]> => del<{ downloads: ModelDownload[] }>(downloadUrl(id)).then(listOf),

  pauseAll: (): Promise<ModelDownload[]> => post<{ downloads: ModelDownload[] }>(`${API_ENDPOINTS.modelHubDownloads}/pause`).then(listOf),

  resumeAll: (): Promise<ModelDownload[]> => post<{ downloads: ModelDownload[] }>(`${API_ENDPOINTS.modelHubDownloads}/resume`).then(listOf),

  /** Takes the finished ones off the list; their files stay. */
  clearFinished: (): Promise<ModelDownload[]> => del<{ downloads: ModelDownload[] }>(API_ENDPOINTS.modelHubDownloads).then(listOf),

  /** Deletes a finished download's files from the model folder. */
  deleteFile: (id: string): Promise<ModelDownload[]> => del<{ downloads: ModelDownload[] }>(`${downloadUrl(id)}/file`).then(listOf),

  speed: (): Promise<DownloadSpeed> => get<DownloadSpeed>(API_ENDPOINTS.modelHubSpeed),

  /** Holds for the downloads under way too. */
  setSpeed: (gentle: boolean): Promise<DownloadSpeed> => put<DownloadSpeed>(API_ENDPOINTS.modelHubSpeed, { gentle }),

  account: (): Promise<HubAccountStatus> => get<HubAccountStatus>(API_ENDPOINTS.modelHubAccount),

  connect: (token: string): Promise<HubAccountStatus> => put<HubAccountStatus>(API_ENDPOINTS.modelHubAccount, { token }),

  disconnect: (): Promise<HubAccountStatus> => del<HubAccountStatus>(API_ENDPOINTS.modelHubAccount),

  /** What the finished file says about itself, to add it as a model. */
  file: (id: string): Promise<DownloadedModelFile> => get<DownloadedModelFile>(`${downloadUrl(id)}/file`),
}
