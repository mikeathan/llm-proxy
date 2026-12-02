import { API_ENDPOINTS } from '../../constants/api'
import type { HttpSource, SourceBody, SourcesAnswer, SourceTestAnswer } from '../../types/panels'
import { del, get, post, put } from '../httpClient'

// The writes and the test need the passphrase again; the shared HTTP client asks for it and sends the request once more.
export const SourcesService = {
  list: (): Promise<SourcesAnswer> => get<SourcesAnswer>(API_ENDPOINTS.sources),
  add: (body: SourceBody): Promise<HttpSource> => post<HttpSource>(API_ENDPOINTS.sources, body),
  update: (body: SourceBody): Promise<HttpSource> => put<HttpSource>(API_ENDPOINTS.sources, body),
  remove: (name: string): Promise<void> => del<void>(`${API_ENDPOINTS.sources}?name=${encodeURIComponent(name)}`),
  test: (body: SourceBody): Promise<SourceTestAnswer> => post<SourceTestAnswer>(API_ENDPOINTS.sourcesTest, body),
}
