import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// A new chat (ADR-0101, ADR-0168): the heading, the "worth a look" line, a few examples and the way to all of them, around the message box on a roomy
// screen and above it on a phone. The list opens by the button, the + menu or /can: a window with the sections at its side, on a phone a sheet with tabs. Geometry is read from the page:
// happy-dom cannot measure any of it.
const idea = (title: string, say: string, tool?: string) => ({ title, say, ...(tool ? { tool } : {}) })
const IDEAS = [
  { id: 'make', title: 'Make something to use', ideas: [
    idea('Live gauge', "Build a widget: a round gauge of this computer's memory and CPU use, green to red", 'propose_widget'), idea('Calculator', 'Build a widget: a calculator with a history of the last sums', 'propose_widget'),
    idea('Focus timer', 'Build a widget: a focus timer with work and break rounds', 'propose_widget'), idea('Snake game', 'Build a widget: a snake game for the arrow keys, and for swipes on a phone', 'propose_widget')] },
  { id: 'dashboard', title: 'Put it on your dashboard', ideas: [idea("Today's weather", "Make a dashboard panel with today's weather", 'propose_panel'), idea('Numbers from a service', 'Make a dashboard panel from jellyfin', 'propose_panel')] },
  { id: 'told', title: 'Be told when it matters', ideas: [idea('Disk filling up', 'Tell me when the disk is over 80%', 'propose_watch'), idea('A reminder', 'Remind me tomorrow at 9 to ')] },
  { id: 'auto', title: 'Have it done for you', ideas: [idea('Nightly network scan', 'Scan my network every night at 2', 'draft_setup')] },
  { id: 'check', title: 'Check your computer and network', ideas: [idea('Slow computer', 'Why is my computer slow? What is using the CPU?'), idea('What the audit found', 'What did the last network audit find?')] },
  { id: 'find', title: 'Look something up', ideas: [idea("This week's weather", 'What is the weather like this week?')] },
]
const CAPABILITIES = {
  ideas: IDEAS,
  ready: 10, needs_you: 1, off: 2,
  look: [
    { text: 'nightly-scan failed', to: 'automations', note: 'today 02:00' },
    { text: '3 new findings in the last audit', say: 'Explain the 3 new findings from the last network audit', note: 'today 02:10' },
  ],
  areas: [
    { id: 'build', title: 'Build with the assistant', summary: 'drafts you check before anything is saved', items: [
      { label: 'Set up an automation', tool: 'draft_setup', status: 'ready', try: 'Set up an automation that ', more: [{ say: 'Scan my network every night at 2' }] },
      { label: 'Make a dashboard panel', tool: 'propose_panel', status: 'ready', try: 'Make a dashboard panel that shows ' },
      { label: 'Connect a service (HTTP source)', tool: 'propose_source', status: 'ready', try: 'Set up a source for my ' },
    ] },
    { id: 'files', title: 'Files', summary: 'workspace-1 and 1 granted folder', items: [
      { label: 'Read and change files in the workspace', tool: 'read_file', status: 'ready' },
      { label: 'Look in a folder you granted', tool: 'read_file', status: 'ready', detail: '/Users/me/Documents/notes' },
    ] },
    { id: 'network', title: 'Network', summary: 'ranges: 192.168.1.0/24', items: [
      { label: 'Scan a device or address', tool: 'network_scan', status: 'ready', try: 'Scan my network for devices', detail: 'ranges: 192.168.1.0/24', more: [{ say: 'Scan 192.168.1.31', note: 'Doorbell · first seen Wed' }] },
      { label: 'Read what the last audit found', tool: 'network_findings', status: 'ready' },
      { label: 'Services and versions', status: 'off', fix: 'Switch it on in the network audit settings.', fix_to: 'scan_profiles' },
    ] },
    { id: 'computer', title: 'This computer', summary: 'checks only, never changes', items: [
      { label: 'Check this computer for changes', tool: 'host_check', status: 'needs_you', fix: 'A guardrail setting turns this off. You can change it in Settings, Agent Guardrails.', fix_to: 'guardrails' },
      { label: 'Look for secrets in agent files', tool: 'agent_secrets_check', status: 'ready' },
    ] },
    { id: 'reminders', title: 'Reminders', summary: 'in plain words', items: [{ label: 'Remind me at a time', tool: 'schedule_reminder', status: 'ready' }] },
    { id: 'services', title: 'Your services', summary: '1 of 1 ready', items: [
      { label: 'Read jellyfin (HTTP source)', status: 'ready', try: 'What does jellyfin say about counts?', detail: 'reads: counts, playing', more: [{ say: 'What does jellyfin say about playing?' }, { say: 'Make a dashboard panel from jellyfin' }] },
    ] },
  ],
}

async function open(page: Page, capabilities: object = CAPABILITIES) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: 'workspace-1' }],
      '/conversation/sessions/workspace-1': [],
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/capabilities': capabilities,
      '/commands': { commands: [{ name: 'can', usage: '/can', summary: 'What I can do here', examples: [] }] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('workspaces/workspace-1/assistant')
  await page.evaluate(() => document.fonts.ready)
}

const sheetOf = (page: Page) => page.locator('[data-test="capability-sheet"] [role="dialog"]')
const section = (page: Page, name: string) => sheetOf(page).locator('[data-test="capability-section"]', { hasText: name })

test('a roomy screen shows a few examples in a centred column, and all of them in the panel', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'roomy layout')
  await open(page)
  await expect(page.locator('[data-test="home-ideas"] [data-test="capability-idea"]')).toHaveCount(6)
  await expect(page.locator('[data-test="capability-look"]')).toContainText('2 things worth a look')
  // One centred column: its middle is the chat area's middle, and it is no wider than the reading column (46rem).
  const column = (await page.locator('[data-test="chat-empty"]').boundingBox())!
  const chat = (await page.locator('.message-container').boundingBox())!
  expect(Math.round(column.width)).toBeLessThanOrEqual(736)
  expect(Math.abs(column.x + column.width / 2 - (chat.x + chat.width / 2))).toBeLessThan(12)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'home-desktop')

  await page.locator('[data-test="home-open"]').click()
  const sheet = sheetOf(page)
  const panel = (await sheet.boundingBox())!
  expect(Math.abs(panel.x + panel.width / 2 - 720)).toBeLessThan(12)
  expect(panel.width).toBeLessThanOrEqual(1024)
  await expect(sheet.locator('input[type="search"]')).toBeFocused()
  await expect(sheet.locator('[data-test="capability-ideas"]')).toHaveCount(6)
  // The sections are beside the examples, and two examples stand beside each other.
  const [one, two] = [await sheet.locator('[data-test="capability-idea"]').nth(0).boundingBox(), await sheet.locator('[data-test="capability-idea"]').nth(1).boundingBox()]
  expect(two!.y).toBe(one!.y)
  expect((await section(page, 'Network').boundingBox())!.x).toBeLessThan(one!.x)
  await lookAt(page, info, 'sheet-desktop')
  await section(page, 'Network').click()
  await expect(sheet.locator('[data-test="capability-item"]')).toHaveCount(2)
  // One size for every section: the window does not jump.
  expect((await sheet.boundingBox())!.height).toBe(panel.height)
  await lookAt(page, info, 'sheet-desktop-area')
  await section(page, 'To set up').click()
  await expect(sheet.locator('[data-test="capability-fix-link"]')).toBeVisible()
  await lookAt(page, info, 'sheet-desktop-setup')
  await sheet.locator('input[type="search"]').fill('weather')
  await expect(sheet.locator('[data-test="capability-idea"]')).toHaveCount(2)
  await sheet.locator('[data-test="capability-idea"]').first().click()
  await expect(page.getByLabel('Message the assistant')).toHaveValue("Make a dashboard panel with today's weather")
  await expect(sheet).toHaveCount(0)
})

// The owner's report (2026-12-01): on a laptop the empty chat scrolled. The home must fit the chat area with no scroll bar and no jump-to-bottom arrow.
for (const viewport of [{ width: 1440, height: 900 }, { width: 1366, height: 768 }, { width: 1280, height: 720 }]) {
  test.describe(`a ${viewport.width}x${viewport.height} screen`, () => {
    test.use({ viewport })
    test('the capability home fits without scrolling', async ({ page }, info) => {
      test.skip(info.project.name !== 'desktop', 'roomy layout')
      await open(page)
      await expect(page.locator('[data-test="capability-idea"]')).toHaveCount(6)
      await lookAt(page, info, `home-${viewport.width}`)
      const fit = await page.locator('.message-container').evaluate((el) => ({ scroll: el.scrollHeight, client: el.clientHeight }))
      expect(fit.scroll).toBeLessThanOrEqual(fit.client)
      await expect(page.locator('.scroll-to-bottom')).toHaveCount(0)
    })
  })
}

test.describe('a tablet', () => {
  test.use({ viewport: { width: 820, height: 1100 } })
  test('the new chat sits in the middle and its bar at the top', async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'one run is enough')
    await open(page)
    const strip = (await page.getByRole('banner').boundingBox())!
    const bar = (await page.locator('.chat-header').boundingBox())!
    expect(bar.y - (strip.y + strip.height)).toBeLessThan(4)
    const box = (await page.locator('[data-test="composer-actions"]').boundingBox())!
    expect(box.y).toBeGreaterThan(300)
    await lookAt(page, info, 'home-tablet')
  })
})

test('a phone shows four examples; one button opens the sheet, /can opens it too', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page)
  await expect(page.locator('[data-test="capability-idea"]')).toHaveCount(4)
  await expect(page.locator('[data-test="capability-look"]')).toContainText('2 things worth a look')
  const button = page.locator('[data-test="home-open"]')
  await expect(button).toContainText('See everything I can do')
  expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'home-phone')

  await button.click()
  const sheet = page.locator('[data-test="capability-sheet"]')
  await expect(sheet.locator('[data-test="capability-ideas"]')).toHaveCount(6)
  for (const b of await sheet.locator('[data-test="capability-idea"]').all()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'sheet-phone')
  await sheet.getByRole('radio', { name: 'Everything' }).click()
  await expect(sheet.locator('[data-test="capability-section"]')).toHaveCount(7)
  for (const b of await sheet.locator('[data-test="capability-section"]').all()) expect((await b.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await lookAt(page, info, 'sheet-phone-everything')
  await section(page, 'Network').click()
  await expect(sheet.locator('[data-test="capability-use-note"]')).toHaveText('Doorbell · first seen Wed')
  await lookAt(page, info, 'sheet-phone-area')
  await sheet.locator('[data-test="capability-back"]').click()
  await section(page, 'To set up').click()
  await expect(sheet.locator('[data-test="capability-fix-link"]')).toBeVisible()
  await lookAt(page, info, 'sheet-phone-setup')
  await page.keyboard.press('Escape')
  await expect(sheet).toHaveCount(0)

  await page.getByLabel('Message the assistant').fill('/can')
  await page.getByLabel('Message the assistant').press('Enter')
  await expect(sheet).toBeVisible()
  await expect(page.getByLabel('Message the assistant')).toHaveValue('')
  await page.keyboard.press('Escape')

  // Picking it from the slash menu types '/can ' (with the space) and Enter sends it: the same sheet, no stray text left behind.
  await page.getByLabel('Message the assistant').fill('/')
  await page.locator('[data-test="slash-command-can"]').click()
  await page.getByLabel('Message the assistant').press('Enter')
  await expect(sheet).toBeVisible()
  await expect(page.getByLabel('Message the assistant')).toHaveValue('')
})

test('the + menu opens the same list', async ({ page }) => {
  await open(page)
  await page.getByRole('button', { name: 'More actions' }).click()
  await page.locator('[data-test="more-capabilities"]').click()
  await expect(page.locator('[data-test="capability-sheet"]')).toBeVisible()
})

// The script line names the sources a script can be built over, each with its kind, behind the line's one toggle (ADR-0154).
const SCRIPT_LINE = {
  label: 'Reshape or compute with a script', tool: 'propose_script_source', status: 'ready', try: 'Build a script that ',
  sources: [
    { name: 'pihole', kind: 'http', say: 'Build a script over the summary read of pihole that ' },
    { name: 'jellyfin', kind: 'http', say: 'Build a script over the sizes read of jellyfin that ' },
    { name: 'nodeherder', kind: 'mcp', say: 'Build a script over the devices read of nodeherder that ' },
  ],
  note: 'Reshapes one source\'s current answer only: no history, internet, files or secrets. Takes a few minutes; add it from its card.',
  notice: 'cautious (MCP) is built over only when set to Allow and given a saved read: both are set under Agents, Tools.',
  fix_to: 'agent_tools',
  more: [
    { say: 'Build a script that ranks the 5 largest by size in the sizes read of jellyfin and shows them as a list' },
    { say: 'Build a script that ranks the 5 most played in the playcounts read of jellyfin and shows them as a list' },
    { say: 'Build a script that lists the devices read of nodeherder with just the name and the state of each, as a table' },
    { say: 'Build a script that counts the entries by level or type in the logs read of pihole and shows them as a table' },
    { say: 'Build a script that lists the 5 highest rated in the ratings read of jellyfin with their ratings' },
  ],
}
const WITH_SCRIPT = { ...CAPABILITIES, areas: CAPABILITIES.areas.map((a) => (a.id === 'build' ? { ...a, items: [...a.items, SCRIPT_LINE] } : a)) }

test('the script line names its sources with their kind, says its own words once and says what is still to set up', async ({ page }, info) => {
  await open(page, WITH_SCRIPT)
  await page.locator('[data-test="home-open"]').click()
  if (info.project.name === 'mobile') await sheetOf(page).getByRole('radio', { name: 'Everything' }).click()
  await section(page, 'Build with the assistant').click()
  const line = page.locator('[data-test="capability-item"]', { hasText: 'Reshape or compute with a script' })
  await expect(line.locator('[data-test="capability-use"]')).toHaveCount(3)
  await expect(line.locator('[data-test="capability-notice"]')).toBeVisible()
  await line.locator('[data-test="capability-expand"]').click()
  await expect(line.locator('[data-test="capability-source"]')).toHaveText(['pihole HTTP', 'jellyfin HTTP', 'nodeherder MCP'])
  await expect(line.locator('[data-test="capability-use"]')).toHaveCount(6)
  await expect(line.locator('[data-test="capability-use"]').first()).toHaveText('Build a script that…')
  await expect(line.locator('[data-test="capability-note"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'script-line-open')
  await line.locator('[data-test="capability-source"]', { hasText: 'nodeherder' }).click()
  await expect(page.getByLabel('Message the assistant')).toHaveValue('Build a script over the devices read of nodeherder that ')
})
