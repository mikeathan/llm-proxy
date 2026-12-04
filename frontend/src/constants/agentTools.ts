import type { ChoiceOption } from '../types/ui'

// The parts of Agents · Tools (one at a time).
export const AGENTS_TOOLS_LABEL = 'Tools'
export const AGENTS_TOOLS_OPTIONS: ChoiceOption[] = [
  { value: 'servers', label: 'MCP servers' },
  { value: 'sources', label: 'HTTP sources' },
  { value: 'panels', label: 'Panels' },
]
