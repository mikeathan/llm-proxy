import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Device names on screen only: the answer names an address (the model never sees the owner's names) and the chat adds the owner's
// name beside its first mention, as muted text. Code keeps the address bare.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_labels'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-02T09:00:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'What did the last network audit find?', run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: 'One finding: Telnet is open on 192.168.50.125 port 23. Run `telnet 192.168.50.125` to see it. 192.168.50.125 is the only one.' },
  ],
}

test('an answer shows the owner\'s name beside a named address, once, and not in code', async ({ page }, info) => {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'audit', updated_at: '2026-12-02T09:00:00Z', source: 'manual' }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/netaudit/devices': { devices: [{ mac: 'aa', ip: '192.168.50.125', name: 'Office NAS' }], gateway: {}, baselined: true, updated_at: '2026-12-02T09:00:00Z' },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  const label = page.locator('.device-label')
  await expect(label).toHaveCount(1)
  await expect(label).toHaveText('(Office NAS)')
  await expect(page.locator('.markdown-body code')).toHaveText('telnet 192.168.50.125')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'device-label')
})
