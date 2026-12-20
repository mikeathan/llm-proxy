import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// A new chat (ADR-0101): on a roomy screen a centred column with the heading, the "worth a look" line and one row of area names, one area
// opening beneath it; on a phone nothing is listed until the owner asks, by the button, the + menu or /can. Geometry is read from the page:
// happy-dom cannot measure any of it.
const CAPABILITIES = {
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

// Shaped like vertex's panel on 2026-12-01: every line ready, so every line is a button (the tallest kind of line).
const ready = (label: string, more: { say: string }[] = []) => ({ label, status: 'ready', try: label, ...(more.length ? { more } : {}) })
const LIVE_SHAPED = {
  ready: 13, needs_you: 0, off: 0,
  areas: [
    { id: 'build', title: 'Build with the assistant', summary: 'drafts you check before anything is saved', items: [ready('Set up an automation'), ready('Make a dashboard panel'), ready('Connect a service (HTTP source)')] },
    { id: 'files', title: 'Files', summary: 'workspace-1 and 1 granted folder', items: [ready('Read and change files in the workspace'), ready('Look in a folder you granted')] },
    { id: 'network', title: 'Network', summary: 'ranges: 10.99.99.5/32, 192.168.50.0/24', items: [ready('Scan a device or address'), ready('Read what the last audit found'), ready('Start my network audit now')] },
    { id: 'computer', title: 'This computer', summary: 'checks only, never changes', items: [ready('Check this computer for changes', [{ say: "What on this computer is different from the audit's first look?" }]), ready('Look for secrets in agent files'), ready('See what uses CPU and memory', [{ say: 'Which program uses the most memory (RAM)?' }, { say: 'Why is my computer slow? What is using the CPU?' }, { say: 'Is my computer short of memory or using swap?' }])] },
    { id: 'reminders', title: 'Reminders', summary: 'in plain words', items: [ready('Remind me at a time'), ready('List my reminders', [{ say: 'Give me a weekly review: my reminders, what the last network audit found and the weather this week' }])] },
    { id: 'services', title: 'Your services', summary: '2 of 2 ready', items: [ready('Read jellyfin (HTTP source)'), ready('Ask nodeherder (MCP server)')] },
  ],
}

// The same home with the Web area the real panel shows when search is on: three lines, the last one the weather tool (v0.172.0).
const WITH_WEB = {
  ...LIVE_SHAPED, ready: 16,
  areas: [...LIVE_SHAPED.areas, { id: 'web', title: 'The web', summary: 'search and read pages', items: [ready('Search the web'), ready('Read a web page'), ready('Weather at my place', [{ say: 'What is the weather like this week?' }, { say: 'Do I need a jacket tomorrow?' }])] }],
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

test('a roomy screen opens minimal and centred, and opens one area beneath the row', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'roomy layout')
  await open(page)
  await expect(page.locator('[data-test="home-area"]')).toHaveCount(6)
  await expect(page.locator('[data-test="capability-item"]')).toHaveCount(0)
  await expect(page.locator('[data-test="capability-look"]')).toContainText('2 things worth a look')
  // One centred column: its middle is the chat area's middle, and it is no wider than 720px.
  const column = (await page.locator('[data-test="chat-empty"]').boundingBox())!
  const chat = (await page.locator('.message-container').boundingBox())!
  expect(column.width).toBeLessThanOrEqual(720)
  expect(Math.abs(column.x + column.width / 2 - (chat.x + chat.width / 2))).toBeLessThan(12)
  const heading = (await page.locator('[data-test="chat-empty"] h3').boundingBox())!
  const box = (await page.locator('textarea[aria-label="Message the assistant"]').boundingBox())!
  expect(heading.y).toBeGreaterThan(80)
  expect(heading.y + heading.height).toBeLessThan(box.y - 60)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'home-desktop')

  // Opening an area adds its lines beneath the row and never moves the heading.
  await page.locator('[data-test="home-area"]', { hasText: 'Network' }).click()
  await expect(page.locator('[data-test="home-area-lines"] [data-test="capability-item"]')).toHaveCount(2)
  await expect(page.locator('[data-test="capability-off"]')).toContainText('Services and versions')
  expect((await page.locator('[data-test="chat-empty"] h3').boundingBox())!.y).toBe(heading.y)
  await page.locator('[data-test="capability-look-toggle"]').click()
  await lookAt(page, info, 'home-desktop-open')

  // The tools row opens the same list as a panel on the right, not a bottom sheet across the screen.
  await page.locator('[data-test="tools-capabilities"]').click()
  const sheet = page.locator('[data-test="capability-sheet"] [role="dialog"]')
  await expect(sheet).toBeVisible()
  const panel = (await sheet.boundingBox())!
  expect(panel.x + panel.width).toBeGreaterThan(1400)
  expect(panel.width).toBeLessThan(420)
  await lookAt(page, info, 'sheet-desktop')
  // The sheet (not the home) says what waits on the owner in one quiet line; Show lists it with its fix link, inside the panel.
  await expect(sheet.locator('[data-test="capability-needs"]')).toContainText('1 needs you')
  await sheet.locator('[data-test="capability-needs-toggle"]').click()
  await expect(sheet.locator('[data-test="capability-needs-list"] [data-test="capability-fix-link"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'sheet-desktop-needs')
  await expect(page.locator('[data-test="chat-empty"] [data-test="capability-needs"]')).toHaveCount(0)
})

// The owner's report (2026-12-01): on a laptop the empty chat scrolled. The home must fit the chat area on the default desktop and on a
// 1366x768 and a 1280x720 laptop, with no scroll bar and no jump-to-bottom arrow, with its largest area (Network, three lines) open.
for (const viewport of [{ width: 1440, height: 900 }, { width: 1366, height: 768 }, { width: 1280, height: 720 }]) {
  test.describe(`a ${viewport.width}x${viewport.height} screen`, () => {
    test.use({ viewport })
    test('the capability home fits without scrolling', async ({ page }, info) => {
      test.skip(info.project.name !== 'desktop', 'roomy layout')
      await open(page, LIVE_SHAPED)
      await expect(page.locator('[data-test="home-area"]')).toHaveCount(6)
      await page.locator('[data-test="home-area"]', { hasText: 'Network' }).click()
      await lookAt(page, info, `home-${viewport.width}`)
      const area = page.locator('.message-container')
      const fit = await area.evaluate((el) => ({ scroll: el.scrollHeight, client: el.clientHeight }))
      expect(fit.scroll).toBeLessThanOrEqual(fit.client)
      await expect(page.locator('.scroll-to-bottom')).toHaveCount(0)
    })
  })
}

// The Web area's third line (the weather tool, v0.172.0) must not make the home taller than Network's three lines. With seven areas the row of
// area names wraps on a 1280x720 screen; the one-bar header (audit N8) gives the 46 px back, and the next test pins that the home then fits.
test('the web area with the weather line is no taller than the network area', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'roomy layout')
  await open(page, WITH_WEB)
  const height = () => page.locator('.message-container').evaluate((el) => el.scrollHeight)
  await page.locator('[data-test="home-area"]', { hasText: 'Network' }).click()
  const network = await height()
  await page.locator('[data-test="home-area"]', { hasText: 'The web' }).click()
  await expect(page.locator('[data-test="home-area-lines"] [data-test="capability-item"]')).toHaveCount(3)
  expect(await height()).toBeLessThanOrEqual(network)
})

test.describe('a 1280x720 screen with seven areas', () => {
  test.use({ viewport: { width: 1280, height: 720 } })
  test('the home fits whichever area is open', async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'roomy layout')
    await open(page, WITH_WEB)
    const areas = page.locator('[data-test="home-area"]')
    await expect(areas).toHaveCount(7)
    const count = await areas.count()
    for (let i = 0; i < count; i++) {
      await areas.nth(i).click()
      const fit = await page.locator('.message-container').evaluate((el) => ({ scroll: el.scrollHeight, client: el.clientHeight }))
      expect(fit.scroll, `area ${i}`).toBeLessThanOrEqual(fit.client)
    }
    await expect(page.locator('.scroll-to-bottom')).toHaveCount(0)
  })
})

test('a phone lists nothing by default: one button opens the sheet, /can opens it too', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page)
  await expect(page.locator('[data-test="home-area"]')).toHaveCount(0)
  await expect(page.locator('[data-test="capability-look"]')).toContainText('2 things worth a look')
  const button = page.locator('[data-test="home-open"]')
  await expect(button).toContainText('What can I do here?')
  expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'home-phone')

  await button.click()
  const sheet = page.locator('[data-test="capability-sheet"]')
  await expect(sheet.locator('[data-test="capability-area"]')).toHaveCount(6)
  // Every area starts closed; a dot marks the one waiting on the owner.
  await expect(sheet.locator('[data-test="capability-area"][open]')).toHaveCount(0)
  await expect(sheet.locator('[data-test="capability-area-waits"]')).toHaveCount(1)
  await lookAt(page, info, 'sheet-phone')
  await sheet.locator('[data-test="capability-area"] summary', { hasText: 'Network' }).click()
  await sheet.locator('[data-test="capability-area"][open] [data-test="capability-expand"]').first().click()
  await expect(sheet.locator('[data-test="capability-more-note"]')).toHaveText('Doorbell · first seen Wed')
  await lookAt(page, info, 'sheet-phone-open')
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

test('the + menu on a phone opens the same list', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page)
  await page.getByRole('button', { name: 'Commands and memory' }).click()
  await page.locator('[data-test="more-capabilities"]').click()
  await expect(page.locator('[data-test="capability-sheet"]')).toBeVisible()
})

// More ways to ask (hardening): a line with more sentences shows its fold beside the label, so the home still fits, and the processes line is
// found by the words a person uses (RAM, slow, program).
test('the processes line unfolds beside its label and its sentences use the message box', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'roomy layout')
  await page.setViewportSize({ width: 1280, height: 720 })
  await open(page, LIVE_SHAPED)
  await page.locator('[data-test="home-area"]', { hasText: 'This computer' }).click()
  const row = page.locator('[data-test="home-area-lines"] [data-test="capability-item"]', { hasText: 'See what uses CPU and memory' })
  const label = (await row.locator('[data-test="capability-use"]').boundingBox())!
  const fold = (await row.locator('[data-test="capability-expand"]').boundingBox())!
  expect(Math.abs(fold.y + fold.height / 2 - (label.y + label.height / 2))).toBeLessThan(16)
  await row.locator('[data-test="capability-expand"]').click()
  await expect(row.locator('[data-test="capability-more-use"]', { hasText: 'RAM' })).toBeVisible()
  // Unfolded, the three sentences are tight rows (28 px), so the home still fits above the message box (owner report 2026-12-05: they ran below it).
  const fit = await page.locator('.message-container').evaluate((el) => ({ scroll: el.scrollHeight, client: el.clientHeight }))
  expect(fit.scroll).toBeLessThanOrEqual(fit.client)
  await lookAt(page, info, 'home-processes-open')
})

// The script line names the sources a script can be built over, each with its kind, and folds a long list of ideas behind Show more (ADR-0154).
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

test('the script line names its sources with their kind, lists its ideas as bullets and says what is still to set up', async ({ page }, info) => {
  await open(page, WITH_SCRIPT)
  if (info.project.name === 'mobile') {
    await page.locator('[data-test="home-open"]').click()
    await page.locator('[data-test="capability-sheet"] [data-test="capability-area"] summary', { hasText: 'Build with the assistant' }).click()
  }
  else await page.locator('[data-test="home-area"]', { hasText: 'Build' }).click()
  const line = page.locator('[data-test="capability-item"]', { hasText: 'Reshape or compute with a script' })
  await line.locator('[data-test="capability-expand"]').click()
  await expect(line.locator('[data-test="capability-source"]')).toHaveText(['pihole HTTP', 'jellyfin HTTP', 'nodeherder MCP'])
  await expect(line.locator('[data-test="capability-more-use"]')).toHaveCount(5)
  await expect(line.locator('[data-test="capability-more-lead"]')).toHaveText('Build a script that…')
  await expect(line.locator('[data-test="capability-note"]')).toBeVisible()
  await expect(line.locator('[data-test="capability-notice"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'script-line-open')
  await line.locator('[data-test="capability-source"]', { hasText: 'nodeherder' }).click()
  await expect(page.getByLabel('Message the assistant')).toHaveValue('Build a script over the devices read of nodeherder that ')
})
