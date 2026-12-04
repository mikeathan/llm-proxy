import { API_ENDPOINTS } from '../../constants/api'
import type { HttpSource, ShowAsBody, SourceBody, SourceDiscoverAnswer, SourcesAnswer, SourceTestAnswer } from '../../types/panels'
import { del, get, post, put } from '../httpClient'

// The writes and the test need the passphrase again; the shared HTTP client asks for it and sends the request once more.
export const SourcesService = {
  list: (): Promise<SourcesAnswer> => get<SourcesAnswer>(API_ENDPOINTS.sources),
  add: (body: SourceBody): Promise<HttpSource> => post<HttpSource>(API_ENDPOINTS.sources, body),
  update: (body: SourceBody): Promise<HttpSource> => put<HttpSource>(API_ENDPOINTS.sources, body),
  remove: (name: string): Promise<void> => del<void>(`${API_ENDPOINTS.sources}?name=${encodeURIComponent(name)}`),
  test: (body: SourceBody): Promise<SourceTestAnswer> => post<SourceTestAnswer>(API_ENDPOINTS.sourcesTest, body),
  /** Looks for the service's API description and lists the reads it offers; nothing is saved (ADR-0099). */
  /** Sets how one saved value is shown (a named conversion); it asks for the passphrase. */
  showAs: (body: ShowAsBody): Promise<{ show: string }> => post<{ show: string }>(API_ENDPOINTS.sourcesShowAs, body),
  discover: (body: SourceBody): Promise<SourceDiscoverAnswer> => post<SourceDiscoverAnswer>(API_ENDPOINTS.sourcesDiscover, body),
}
