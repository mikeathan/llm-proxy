import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Settings · Agents: on a desktop the list is a bordered rail with an agent already open beside it (the default for chats), not a bare column
// next to an empty pane; on a phone it stays the list alone, one pane at a time. The data is invented in the server's shape.
const agent = (id: string, name: string, summary: string, over: Record<string, unknown> = {}) => ({
  id, name, summary, source: 'builtin', answer_first: true, may_ask: true, memory_save: 'model', reminders: true, default_for: [], ...over,
})
const PROFILES = [
  agent('mine', 'Scout', 'Quick looks at a page or a file, then a one-line answer.', { source: 'user' }),
  agent('builder', 'Builder', 'Reads, writes and fixes code and files — runs after every edit and fixes what fails.'),
  agent('general', 'General', 'Everyday assistant — answers, writing, reminders, look-ups, files and memory.', { default_for: ['assistant'] }),
  agent('operator', 'Operator', 'Works on a machine or network — looks first, changes one thing at a time, reports exactly what it did.'),
  agent('research', 'Research', 'Finds, reads and cites; keeps what a source says apart from what it concludes.', { delegates: ['scout'] }),
  agent('runner', 'Task runner', 'Runs unattended — follows its task step by step, never asks.', { default_for: ['automation'] }),
]

test('a desktop opens an agent beside the rail; a phone starts on the list', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/profiles': PROFILES, '/profiles/general': { ...PROFILES[2], instructions: 'Be useful.', delegating_to: [], replaces_builtin: false } } })
  await page.goto('settings/agents')
  const builder = page.getByRole('button', { name: /Builder/ })
  await expect(builder).toBeVisible()
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'desktop') {
    await expect(page.getByText('Pick an agent to read it')).toHaveCount(0)
    await expect(page.getByRole('button', { name: /General/ })).toHaveAttribute('aria-current', 'true')
    const rail = await builder.boundingBox()
    expect(rail!.width).toBeLessThan(330)
  } else {
    await expect(page.getByRole('button', { name: /General/ })).not.toHaveAttribute('aria-current', 'true')
    expect((await builder.boundingBox())!.width).toBeGreaterThan(330)
  }
  await lookAt(page, testInfo, 'settings-agents', true)
})
