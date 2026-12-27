import { API_ENDPOINTS } from '../../constants/api'
import type { LabBrief, LabChange, LabEdit, LabExperiment, LabModelTotal, LabPurpose, LabWritten } from '../../types/lab'
import type { WidgetFault } from '../../types/widgets'
import { del, get, patch, post, postFile } from '../httpClient'

const at = (id: string) => `${API_ENDPOINTS.labExperiments}/${encodeURIComponent(id)}`

// The Lab's experiments (ADR-0188). The server keeps them and writes their pages; code is only ever read here.
export const LabService = {
  list: (): Promise<{ experiments: LabBrief[]; models: LabModelTotal[] }> => get(API_ENDPOINTS.labExperiments),
  open: (id: string): Promise<LabExperiment> => get(at(id)),
  code: async (id: string, version: number): Promise<string> => (await get<{ code: string }>(`${at(id)}/versions/${version}`)).code,
  /** The address of a version's small picture, for an image. */
  picture: (id: string, version: number): string => `${at(id)}/versions/${version}/picture`,
  savePicture: (id: string, version: number, picture: Blob): Promise<unknown> => postFile(`${at(id)}/versions/${version}/picture`, picture),
  /** Tells the server that a finished page stopped with an error, so that it is in its log. */
  fault: (id: string, version: number, fault: WidgetFault): Promise<unknown> => post(`${at(id)}/versions/${version}/fault`, fault),
  written: (id: string, reply: number, from: number): Promise<LabWritten> => get(`${at(id)}/written?reply=${reply}&from=${from}`),
  create: (request: string, model: string, purpose: LabPurpose): Promise<LabExperiment> => post(API_ENDPOINTS.labExperiments, { request, model, purpose }),
  change: (id: string, from: number, change: LabChange): Promise<LabExperiment> => post(`${at(id)}/change`, { from, ...change }),
  retry: (id: string): Promise<LabExperiment> => post(`${at(id)}/retry`),
  stop: (id: string): Promise<unknown> => post(`${at(id)}/stop`),
  update: (id: string, edit: LabEdit): Promise<LabExperiment> => patch(at(id), edit),
  remove: (id: string): Promise<unknown> => del(at(id)),
  removeAll: (): Promise<unknown> => del(API_ENDPOINTS.labExperiments),
}
