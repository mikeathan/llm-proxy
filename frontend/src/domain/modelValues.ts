import { ENGINE_ARGUMENT_LABEL, VALUE_LABELS, VALUE_SOURCE_LABELS, VALUES_MAY_SHRINK, VALUES_NO_OTHERS } from '../constants/modelTune'
import { MODEL_VALUE_SOURCES, type ModelValue, type ModelValueRow, type ModelValues, type ModelValueSource } from '../types/modelTune'

const labelOf = (v: ModelValue): string => VALUE_LABELS[v.setting] ?? v.setting
const said = (v: ModelValue, by: ModelValueSource): string | undefined => (by === 'server' ? v.default : v[by])

/** Who says a value, in words: the arguments may be the engine's and not the model's own. */
const sourceLabel = (source: ModelValueSource, fromEngine: boolean): string => (source === 'arguments' && fromEngine ? ENGINE_ARGUMENT_LABEL : VALUE_SOURCE_LABELS[source])

/** The settings that something decides, each with what the losing sources say. */
export const decidedRows = ({ settings, args_from_defaults: fromEngine }: ModelValues): ModelValueRow[] =>
  settings
    .filter((v) => v.source !== 'server')
    .map((v) => ({
      setting: v.setting,
      label: labelOf(v),
      value: v.may_shrink ? `${v.in_force} ${VALUES_MAY_SHRINK}` : v.in_force,
      from: sourceLabel(v.source, fromEngine),
      others:
        MODEL_VALUE_SOURCES.filter((by) => by !== v.source && said(v, by))
          .map((by) => `${sourceLabel(by, fromEngine)} ${said(v, by)}`)
          .join(' · ') || VALUES_NO_OTHERS,
    }))

/** The settings left to llama-server, in one line. */
export const defaultsLine = ({ settings }: ModelValues): string =>
  settings
    .filter((v) => v.source === 'server')
    .map((v) => [labelOf(v), v.in_force].filter(Boolean).join(' '))
    .join(' · ')

/** How many settings each source decides, for the folded line. */
export function valuesSummary({ settings, args_from_defaults: fromEngine }: ModelValues): string {
  return MODEL_VALUE_SOURCES.filter((by) => by !== 'server')
    .map((by) => ({ by, n: settings.filter((v) => v.source === by).length }))
    .filter(({ n }) => n > 0)
    .map(({ by, n }) => `${sourceLabel(by, fromEngine)} ${n}`)
    .join(' · ')
}
