import { API_ENDPOINTS } from '../../constants/api'
import type { SystemMetrics, ProcessLogs, ServiceFootprint } from '../../types/metrics'
import type { LogLevel } from '../../types/api'
import { get, put, del } from '../httpClient'

export const MetricsApiService = {
  fetchMetrics: (): Promise<SystemMetrics> =>
    get<SystemMetrics>(API_ENDPOINTS.metrics),

  fetchFootprint: (): Promise<ServiceFootprint> =>
    get<ServiceFootprint>(API_ENDPOINTS.metricsFootprint),

  fetchLogs: (): Promise<ProcessLogs> =>
    get<ProcessLogs>(API_ENDPOINTS.logs),

  // offset is the byte position the last read ended at; the server then returns only the lines after it
  // (reset: true means the text replaces what the client holds: first read, cleared or rotated file).
  fetchAppLogs: (offset?: number): Promise<{ logs: string; offset?: number; reset?: boolean }> =>
    get<{ logs: string; offset?: number; reset?: boolean }>(
      offset === undefined ? API_ENDPOINTS.appLogs : `${API_ENDPOINTS.appLogs}?offset=${offset}`,
    ),

  clearLogs: (): Promise<void> =>
    del<void>(API_ENDPOINTS.logs),

  clearAppLogs: (): Promise<void> =>
    del<void>(API_ENDPOINTS.appLogs.replace('/tail', '')),

  fetchLogLevel: async (): Promise<LogLevel> => {
    const data = await get<{ level: LogLevel }>(API_ENDPOINTS.logLevel)
    return data.level
  },

  updateLogLevel: (level: LogLevel): Promise<void> =>
    put<void>(API_ENDPOINTS.logLevel, { level }),
}
