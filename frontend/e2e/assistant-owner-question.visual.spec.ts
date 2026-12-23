import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The assistant's question in the place of its answer: a button per choice while it is the last thing said, only the question after that.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_question'
const ask = (id: string, question: string, choices: string[]) => [
  { role: 'assistant', content: '', tool_calls: [{ id, type: 'function', function: { name: 'ask_owner', arguments: JSON.stringify({ question, choices }) } }] },
  { role: 'tool', content: '"Asked. The owner\'s next message is their answer."', tool_call_id: id },
  { role: 'assistant', content: `${question}\n\n- ${choices.join('\n- ')}` },
]
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-02T09:00:00Z',
  history: [
    { role: 'user', content: 'Make a dashboard panel with the temperature' },
    ...ask('c1', 'Which room do you mean?', ['Kitchen', 'Bedroom']),
    { role: 'user', content: 'Bedroom' },
    ...ask('c2', 'You have two bedroom sensors. Which one do you mean?', ['Bedroom front', 'Bedroom back', 'Both, on one panel, with the front sensor first and the back sensor second']),
  ],
}

for (const colorScheme of ['dark', 'light'] as const) {
  test(`a question from the assistant has its choices as buttons (${colorScheme})`, async ({ page }, info) => {
    await mockAdminApi(page, {
      answers: {
        '/dispatcher/workspaces': [{ id: WORKSPACE }],
        [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'panel', updated_at: '2026-12-02T09:00:00Z', source: 'manual' }],
        [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
        '/active-runs': { holders: [], queued: [], lanes: [] },
      },
    })
    await page.emulateMedia({ colorScheme })
    await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
    await expect(page.locator('[data-test="owner-question"]')).toHaveCount(2)
    const choices = page.locator('[data-test="owner-choice"]')
    await expect(choices).toHaveCount(3)
    for (const box of await choices.evaluateAll((all) => all.map((el) => el.getBoundingClientRect().height))) expect(box).toBeGreaterThanOrEqual(44)
    await expectNoSidewaysScroll(page)
    await lookAt(page, info, `owner-question-${colorScheme}`)
  })
}
