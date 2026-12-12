import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The slash-command helper above the message box: every command name sits in one column so the descriptions line up, and a command with a live
// preview (/mute) says what it would do. The commands are invented copies of the server's list.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_slash'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-11-30T15:40:00Z',
  history: [{ role: 'system', content: 's' }, { role: 'user', content: 'hello' }, { role: 'assistant', content: 'Hi there.' }],
}
const COMMANDS = {
  commands: [
    { name: 'remind', usage: '/remind <when> <message>', summary: 'Set a reminder: a day and time, then what to remind you of', examples: ['tomorrow 9am call the bank', 'in 2h check the oven'] },
    { name: 'mute', usage: '/mute [hours or 90m]', summary: 'Hold ordinary messages for a while; urgent ones still arrive', examples: ['4', '90m', '0.5'] },
    { name: 'unmute', usage: '/unmute', summary: 'End a mute', examples: [] },
    { name: 'can', usage: '/can', summary: 'What I can do here', examples: [] },
  ],
}

test('the command list aligns its descriptions, and /mute shows its usage and a preview', async ({ page }, testInfo) => {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'hello', updated_at: '2026-11-30T15:40:00Z', source: 'manual', running: false }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/commands': COMMANDS,
      '/commands/preview': { matched: true, command: 'mute', text: 'Would mute until 16:00.' },
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: 'event: ping\ndata: {}\n\n' }))
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  const box = page.getByRole('textbox', { name: 'Message the assistant' })
  await box.fill('/')
  const rows = page.locator('[data-test="slash-helper"] button.slash-row')
  await expect(rows).toHaveCount(4)
  const lefts = await rows.evaluateAll((els) => els.map((el) => (el.children[1] as HTMLElement).getBoundingClientRect().left))
  expect(new Set(lefts.map((x) => Math.round(x))).size).toBe(1)
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'slash-list')
  await box.fill('/mute ')
  await expect(page.locator('[data-test="slash-usage"]')).toContainText('/mute [hours or 90m]')
  await expect(page.locator('[data-test="slash-preview"]')).toContainText('Would mute until')
  await lookAt(page, testInfo, 'slash-mute')
})
