import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Next steps after a chat scan (item 6, mock A; ADR-0095): after the answer the model picks up to three follow-ups and the server writes
// them, shown as chips under the last answer. A tap puts the sentence in the message box; nothing is sent until the owner presses Enter.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_scan'
const ANSWER = '16 devices answered. One is not on your device list: `192.168.50.60`. No problems were found.'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-01T09:00:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'Scan my network for devices', run: { model: 'Qwen3.6 35B A3B', duration_ms: 4100 } },
    { role: 'assistant', content: '16 devices answered. One is not on your device list: `192.168.50.60`. No problems were found.' },
  ],
}
const SESSIONS = [{ id: CONV, snippet: 'Scan my network for devices', updated_at: '2026-12-01T09:00:00Z', source: 'manual', running: true }]
const STEPS = [
  { label: 'Look closer at 192.168.50.60', prompt: 'Scan 192.168.50.60 for services and versions.' },
  { label: 'Scan every device for services', prompt: 'Scan 192.168.50.0/24 for services and versions.' },
  { label: 'Run this scan every night', prompt: 'Set up an automation that runs this discover scan of 192.168.50.0/24 every night.' },
]

const event = (id: string, type: string, payload: object) => `event: agent_update\ndata: ${JSON.stringify({ id, type, channel: 'assistant', conversation_id: CONV, payload })}\n\n`
// The run as the server sends it: started, the answer, done, then "steps are coming" and the next steps, which are asked for after the
// answer. A stream that ends before the steps shows the wait.
const liveBody = (withSteps: boolean, answer = ANSWER) => [
  'event: ping\ndata: {}\n\n',
  event('ev-start-1', 'lifecycle', { phase: 'session_started', conversation_id: CONV, workspace_id: WORKSPACE, snippet: 'Scan my network for devices' }),
  event('ev-answer-1', 'lifecycle', { phase: 'completed', content: answer }),
  event('ev-done-1', 'lifecycle', { phase: 'session_completed', conversation_id: CONV, workspace_id: WORKSPACE }),
  event('ev-wait-1', 'next_steps', { steps: null, pending: true, workspace_id: WORKSPACE }),
  ...(withSteps ? [event('ev-steps-1', 'next_steps', { steps: STEPS, workspace_id: WORKSPACE })] : []),
].join('')

// An answer taller than the screen, so the chips land below the fold unless the chat follows them down.
const LONG_ANSWER = Array.from({ length: 40 }, (_, i) => `${i + 1}. A line of the audit summary that fills the screen.`).join('\n\n')
const LONG_HISTORY = { ...HISTORY, history: [...HISTORY.history.slice(0, 2), { role: 'assistant', content: LONG_ANSWER }] }

// open shows the conversation; with delayMs the live events arrive that long after the page has settled, as steps do after an answer.
async function open(page: Page, withSteps = true, { history = HISTORY, delayMs = 0 } = {}) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: SESSIONS,
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: history,
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', async (route) => {
    if (delayMs) await new Promise((resolve) => setTimeout(resolve, delayMs))
    await route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody(withSteps) })
  })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  await page.evaluate(() => document.fonts.ready)
}

const box = (page: Page) => page.getByRole('textbox', { name: 'Message the assistant' })

test('the scan offers its next steps under the answer, and a tap fills the message box', async ({ page }, info) => {
  await open(page)
  const chips = page.locator('[data-test="next-step"]')
  await expect(chips).toHaveText(STEPS.map((s) => s.label))
  await expect(page.locator('[data-test="chat-empty"]')).toHaveCount(0)
  const answer = (await page.getByText('16 devices answered').boundingBox())!
  const first = (await chips.first().boundingBox())!
  const input = (await box(page).boundingBox())!
  expect(first.y).toBeGreaterThan(answer.y)
  expect(first.y + first.height).toBeLessThanOrEqual(input.y)
  if (info.project.name === 'mobile') expect(first.height).toBeGreaterThanOrEqual(44)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'next-steps')

  await chips.first().click()
  await expect(box(page)).toHaveValue(STEPS[0]!.prompt)
  await expect(box(page)).toBeFocused()
})

test('while the steps are picked a quiet line says so under the answer', async ({ page }, info) => {
  await open(page, false)
  const wait = page.locator('[data-test="next-steps-waiting"]')
  await expect(wait).toHaveText('Finding next steps…')
  await expect(page.locator('[data-test="next-step"]')).toHaveCount(0)
  const answer = (await page.getByText('16 devices answered').boundingBox())!
  expect((await wait.boundingBox())!.y).toBeGreaterThan(answer.y)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'next-steps-waiting')
})

test('steps that arrive after a long answer are scrolled into view while the reader is at the bottom', async ({ page }, info) => {
  await open(page, false, { history: LONG_HISTORY })
  // The browser reconnects when a stream ends; the second stream brings the steps, a few seconds after the answer as on the server.
  let streams = 0
  await page.unroute('**/dispatcher/workspaces/*/live*')
  await page.route('**/dispatcher/workspaces/*/live*', (route) => {
    streams++
    const body = streams === 1
      ? 'retry: 2500\n\n' + liveBody(false, LONG_ANSWER)
      : 'retry: 60000\n\n' + event('ev-steps-1', 'next_steps', { steps: STEPS, workspace_id: WORKSPACE })
    return route.fulfill({ status: 200, contentType: 'text/event-stream', body })
  })
  await page.reload()
  const chips = page.locator('[data-test="next-step"]')
  await expect(chips).toHaveCount(STEPS.length)
  const input = (await box(page).boundingBox())!
  await expect.poll(async () => {
    const last = (await chips.last().boundingBox())!
    return last.y + last.height <= input.y
  }).toBe(true)
})
