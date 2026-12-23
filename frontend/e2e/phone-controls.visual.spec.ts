import { expect, test, type Page } from '@playwright/test'
import { SETTINGS_SECTION_LABELS } from '../src/constants/settings'
import { AGENTS_TABS, AGENTS_TOOLS_SECTIONS, MODELS_PROVIDERS_SEGMENT, MODELS_TABS, NETWORK_SETTINGS_GROUPS, NETWORK_TABS, NEWSROOM_TABS, RADIO_TABS, REMINDERS_TABS, WORKSPACE_SECTIONS } from '../src/types/routes'
import { expectNoSidewaysScroll, mockAdminApi } from './support/adminApi'

// Every control of every page is a finger-sized target on a phone (audit 2026-12-23, C1), and no field is small enough for Safari to zoom in on.
// The size is in the shared controls; this catches a new hand-made one. A small mark counts when the area around it answers for it.
const under = (page: string, parts: readonly string[]) => [page, ...parts.map((part) => `${page}/${part}`)]
const PAGES = [
  'dashboard', 'workspaces', 'activity', 'automations/recordings', ...under('automations', ['new']), ...under('workspaces/notes', [...WORKSPACE_SECTIONS, 'assistant', 'files']),
  ...under('models', [...MODELS_TABS, MODELS_PROVIDERS_SEGMENT]), ...under('network', NETWORK_TABS), ...under('agents', AGENTS_TABS),
  ...AGENTS_TOOLS_SECTIONS.map((section) => `agents/tools?section=${section}`), ...NETWORK_SETTINGS_GROUPS.map((group) => `network/settings?group=${group}`),
  ...under('radio', RADIO_TABS), ...under('reminders', REMINDERS_TABS), ...under('newsroom', NEWSROOM_TABS), ...under('settings', Object.keys(SETTINGS_SECTION_LABELS)),
]
const MIN_TARGET = 44
const MIN_FIELD_TEXT = 16

/** The controls whose tap area, or text, is too small. Links inside a sentence are text, not controls. */
const tooSmall = (page: Page) =>
  page.evaluate(({ target, text }) => {
    const problems: string[] = []
    const name = (el: Element) => `${el.tagName.toLowerCase()} "${(el.getAttribute('aria-label') || el.textContent || el.getAttribute('placeholder') || '').trim().slice(0, 40)}"`
    const where = (el: Element) => `in "${(el.parentElement?.parentElement?.textContent ?? "").trim().slice(0, 40)}"`
    for (const el of document.querySelectorAll<HTMLElement>('button, select, textarea, input:not([type="checkbox"]):not([type="radio"]):not([type="range"]):not([type="hidden"]):not([type="file"]):not([type="color"])')) {
      if (!el.checkVisibility({ visibilityProperty: true, opacityProperty: true })) continue
      el.scrollIntoView({ block: 'center', inline: 'center' })
      const box = el.getBoundingClientRect()
      if (box.width <= 1 || box.height <= 1) continue // for screen readers only
      if (el.matches('input, select, textarea') && parseFloat(getComputedStyle(el).fontSize) < text) problems.push(`${name(el)}: text under ${text}px`)
      if (box.height >= target - 1) continue
      const x = box.x + box.width / 2
      const reach = target / 2 - 1
      const answers = [-reach, reach].every((dy) => {
        const hit = document.elementFromPoint(x, box.y + box.height / 2 + dy)
        return !!hit && (el.contains(hit) || !!hit.closest('label')?.contains(el))
      })
      if (!answers) problems.push(`${name(el)}: ${Math.round(box.height)}px high, ${where(el)}`)
    }
    return [...new Set(problems)]
  }, { target: MIN_TARGET, text: MIN_FIELD_TEXT })

for (const path of PAGES) {
  test(`${path}: every control is finger-sized on a phone`, async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== 'mobile')
    await mockAdminApi(page)
    await page.goto(path)
    await page.waitForLoadState('networkidle')
    await expectNoSidewaysScroll(page)
    expect(await tooSmall(page)).toEqual([])
  })
}
