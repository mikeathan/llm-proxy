import { MCP_READ_NAME_PATTERN } from '../constants/mcp'
import type { McpReadForm, McpReadProblem, McpSavedRead, McpToolParam } from '../types/mcp'

export const blankReadForm = (tool = ''): McpReadForm => ({ name: '', tool, argsText: '', about: '', fields: [] })

export const formOfRead = (read: McpSavedRead): McpReadForm => ({
  name: read.name, tool: read.tool, argsText: read.args && Object.keys(read.args).length ? JSON.stringify(read.args, null, 2) : '', about: read.about ?? '', fields: read.fields ?? [],
})

/** The arguments the owner typed: nothing, or one JSON object. A list, a number or broken text is refused. */
export function parseArgs(text: string): Record<string, unknown> | undefined | null {
  if (text.trim() === '') return undefined
  try {
    const value: unknown = JSON.parse(text)
    return typeof value === 'object' && value !== null && !Array.isArray(value) ? (value as Record<string, unknown>) : null
  } catch {
    return null
  }
}

/** The read a form describes, or the first thing wrong with it. `needName` is false for a test, which saves nothing and so needs no name. */
export function readOfForm(form: McpReadForm, needName = true): { read: McpSavedRead } | { problem: McpReadProblem } {
  if (needName && !MCP_READ_NAME_PATTERN.test(form.name.trim())) return { problem: 'name' }
  if (form.tool.trim() === '') return { problem: 'tool' }
  const args = parseArgs(form.argsText)
  if (args === null) return { problem: 'args' }
  const read: McpSavedRead = { name: form.name.trim() || 'try', tool: form.tool.trim() }
  if (args) read.args = args
  if (form.about.trim()) read.about = form.about.trim()
  if (form.fields.length) read.fields = form.fields.map((f) => ({ label: f.label.trim() || f.path, path: f.path, ...(f.unit ? { unit: f.unit } : {}) }))
  return { read }
}

const emptyOf = (type?: string): unknown => {
  switch (type) {
    case 'array': return []
    case 'object': return {}
    case 'integer': case 'number': return 0
    case 'boolean': return false
    default: return ''
  }
}

/** The arguments box a tool starts with: one JSON object of its required arguments, each empty, for the owner to fill in. Nothing when none is required. */
export function argsTemplate(params: McpToolParam[] | undefined): string {
  const required = (params ?? []).filter((p) => p.required)
  if (!required.length) return ''
  return JSON.stringify(Object.fromEntries(required.map((p) => [p.name, emptyOf(p.type)])), null, 2)
}
