import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// The Briefs topic form: the region list and the words to skip sit level, the feeds box suggests well-known sources while the owner types (the list is
// not cut off by the card), and the browser and "My sources" fit at both widths. The data is invented; the shape is the server's.
const source = (label: string, category: string, target: string, over: Record<string, unknown> = {}) => ({ label, category, kind: 'feed', target, builtin: true, ...over })
const SOURCES = [
  source('BBC News', 'News', 'https://feeds.bbci.co.uk/news/rss.xml'), source('The Guardian World', 'News', 'https://www.theguardian.com/world/rss'),
  source('Ars Technica', 'Technology', 'https://feeds.arstechnica.com/arstechnica/index'), source('The Verge', 'Technology', 'https://www.theverge.com/rss/index.xml'),
  source('CNBC Top News', 'Business and finance', 'https://www.cnbc.com/id/100003114/device/rss/rss.html'),
  source('Reuters', 'Search a publisher', 'site:reuters.com', { kind: 'newssearch' }),
  source('Daily Blog', 'My sources', 'https://blog.example/feed.xml', { id: 9, builtin: false }),
]
const ANSWERS = {
  '/briefs/sources': SOURCES, '/briefs/editions': [], '/briefs/topics': [], '/briefs/issues': [],
  '/newsroom/sources/lookup': { found: true, title: 'Another Blog', sample: [{ title: 'One' }, { title: 'Two' }], choices: [] }, '/briefs/settings': { model_calls_per_day: 0, default: 200, max: 2000 }, '/newsroom/watches': [], '/newsroom/feed': [],
}

test('an empty page offers ready-made topics, and the brief form asks what goes in it', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('newsroom/following')
  await expect(page.locator('[data-test="starter-gallery"]')).toBeVisible()
  await lookAt(page, testInfo, 'starters', true)
  await expectNoSidewaysScroll(page)
  // A brief can be only the owner's home, so the form opens with no topic at all.
  await page.getByRole('button', { name: 'Add an edition' }).click()
  await expect(page.locator('[data-test="edition-blocks"]')).toBeVisible()
  await lookAt(page, testInfo, 'brief-form-empty', true)
  await expectNoSidewaysScroll(page)
})

// Topics by section, and the brief form with sections as tags.
const TOPICS = [
  { id: 1, name: 'UK', category: 'News', queries: ['UK news'], sources: [{ kind: 'feed', label: 'BBC News', target: 'https://feeds.bbci.co.uk/news/rss.xml' }] },
  { id: 2, name: 'Greece', category: 'News', queries: ['Greece'] },
  { id: 3, name: 'War', category: 'News', queries: ['war'] },
  { id: 4, name: 'AI and chips', category: 'Technology', queries: ['AI chips', 'Nvidia'] },
]
test('topics sit under their section and the brief form lists the sections as tags', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...ANSWERS, '/briefs/topics': TOPICS } })
  await page.goto('newsroom/following')
  await expect(page.locator('[data-test="topic-section-group"]')).toHaveCount(2)
  await lookAt(page, testInfo, 'sections', true)
  await expectNoSidewaysScroll(page)
  await page.getByRole('button', { name: 'Add an edition' }).click()
  await page.locator('[data-test="block-news"] label').click()
  await expect(page.locator('[data-test="edition-sections"]')).toBeVisible()
  await lookAt(page, testInfo, 'brief-form', true)
  await expectNoSidewaysScroll(page)
})

test('the topic form: region and skip words level, suggestions while typing, the browser and My sources', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...ANSWERS, '/briefs/topics': [{ id: 1, name: 'Financial', category: 'News' }] } })
  await page.goto('newsroom/following')
  await page.getByRole('button', { name: 'Edit Financial' }).click()
  await lookAt(page, testInfo, 'topic-form', true)

  // The two fields of the last row start and end at the same height, whatever the skip box holds.
  const region = await page.getByLabel('News from').boundingBox()
  const skip = await page.getByRole('textbox', { name: 'Skip stories that mention (optional)' }).locator('xpath=ancestor::*[@data-test="chip-input"]').boundingBox()
  expect(region && skip).toBeTruthy()
  expect(Math.abs(region!.height - skip!.height)).toBeLessThanOrEqual(1)
  // On a phone the two fields stack, so only their heights are compared there.
  if (testInfo.project.name !== 'mobile') expect(Math.abs(region!.y - skip!.y)).toBeLessThanOrEqual(1)

  // Typing a site suggests it, and the list is drawn over the form, not cut off by the card.
  await page.getByRole('combobox', { name: 'Follow a website (optional)' }).fill('guard')
  const option = page.getByRole('option', { name: /The Guardian World/ })
  await expect(option).toBeVisible()
  await lookAt(page, testInfo, 'suggestions', true)
  const hit = await option.evaluate((el) => { const r = el.getBoundingClientRect(); return document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2) === el || el.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)) })
  expect(hit, 'the suggestion is on top, not clipped').toBe(true)
  await option.click()
  await expect(page.getByRole('button', { name: 'Remove The Guardian World' })).toBeVisible()

  // A pasted link in neither list is read and offered for My sources, and fits the screen.
  const feeds = page.getByRole('combobox', { name: 'Follow a website (optional)' })
  await feeds.fill('https://another.example/feed.xml')
  await feeds.press('Enter')
  await expect(page.locator('[data-test="custom-feed"]')).toContainText('Reads fine: Another Blog · 2 recent stories')
  await expect(page.getByRole('button', { name: 'Save to my sources' })).toBeVisible()
  await expectNoSidewaysScroll(page)

  // The browser opens on the group that matches the topic's name.
  await page.locator('[data-test="source-browser"] summary').click()
  await expect(page.locator('[data-test="source-browser"] section').first()).toHaveAttribute('aria-label', 'Business and finance')
  await page.locator('[data-test="source-browser"] button', { hasText: 'Reuters' }).click()
  // A publisher search goes into the topic's searches, as the search itself.
  await expect(page.getByRole('button', { name: 'Remove site:reuters.com' })).toBeVisible()
  await lookAt(page, testInfo, 'browser', true)
  await expectNoSidewaysScroll(page)

  await page.getByRole('button', { name: 'Cancel' }).click()
  await expect(page.locator('[data-test="my-source"]')).toContainText('Daily Blog')
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'my-sources', true)
})

// The edition page: the news in the main column, Home and Your watches beside it on a wide screen and under it on a phone; a card holds a few stories and
// the rest wait behind "Show more"; nothing scrolls sideways. The stories are invented from the shape of a real edition.
const story = (id: number, headline: string, outlet: string, over: Record<string, unknown> = {}) => ({
  pool_id: id, headline, outlets: [outlet], posted: new Date(Date.now() - 2 * 3_600_000).toISOString(), headline_only: true, ...over,
})
const ECONOMY = [
  story(1, 'Stock Futures Rally as Dust Settles After AI-Driven Selloff', 'WSJ'),
  story(2, "Stock Market Outlook: Why the AI Selloff, Fed Rate Hike Fears, and Iran Tensions Threaten a Long Stretch of Falling Prices Across Every Major Index", "Barron's"),
  story(3, 'Asia AI rout puts governments in a bind', 'Breakingviews'),
  story(4, 'AI is making it hard for young people to find work, report says', 'NPR'),
  story(5, 'If the AI bubble bursts, it could create a serious problem for health care', 'STAT'),
  story(6, 'Oil slips as demand worries return', 'Reuters'),
  story(7, 'Bond yields edge higher ahead of the Fed meeting', 'FT'),
]
const DAYS = Array.from({ length: 7 }, (_, i) => {
  const d = new Date(Date.now() - (6 - i) * 86_400_000)
  const date = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  return { date, local: [90, 120, 80, 150, 170, 200, 214][i]!, cloud: [10, 22, 18, 30, 25, 41, 38][i]! }
})
const MODEL_STATS = {
  days: DAYS,
  hours: Array.from({ length: 24 }, (_, h) => ({ local: h >= 7 && h <= 20 ? 4 + ((h * 7) % 11) : 0, cloud: h >= 9 && h <= 17 ? (h * 3) % 5 : 0 })),
  today: [
    { model: 'Qwen3.5 35B A3B', local: true, calls: 128, failed: 2, prompt_tokens: 402_000, completion_tokens: 12_300, tokens_per_sec: 41.2 },
    { model: 'Qwen3.8 27B', local: true, calls: 61, failed: 0, prompt_tokens: 190_000, completion_tokens: 8_000, tokens_per_sec: 33.4 },
    { model: 'LFM2.5-24B-A2B', local: true, calls: 25, failed: 0, prompt_tokens: 58_000, completion_tokens: 2_100, tokens_per_sec: 58.9 },
    { model: 'deepseek-v4.1-flash', local: false, calls: 22, failed: 1, prompt_tokens: 140_000, completion_tokens: 30_000 },
    { model: 'nemotron-3.5-super-vl:free', local: false, calls: 16, failed: 0, prompt_tokens: 52_000, completion_tokens: 9_000 },
  ],
}
// The brief and the feed are read on the dashboard's Newsroom tab (ADR-0089): the dashboard needs the stack on and the shipped boards.
const STACKS_WITH_NEWSROOM = { stacks: ['network', 'agents', 'radio', 'reminders', 'newsroom'].map((id) => ({ id, title: id, purpose: '', on: 2, total: 4, stopped: 0, blocked: 0 })) }
const ON_DASHBOARD = { '/stacks': STACKS_WITH_NEWSROOM, '/dashboard': { boards: [] } }
const READER = 'dashboard?board=newsroom'
const FEED = 'dashboard?board=newsroom-feed'
const EDITION_ANSWERS = {
  ...ANSWERS,
  ...ON_DASHBOARD,
  '/model-stats': MODEL_STATS,
  '/briefs/editions': [{ id: 2, name: 'Morning', ready_by: '07:00', days: [0, 1, 2, 3, 4, 5, 6], collect_every: '2h0m0s', collect_for: '12h0m0s', enabled: true, watches: true, home: true, sections: [{ kind: 'news', topic_id: 1 }, { kind: 'news', topic_id: 2 }, { kind: 'news', topic_id: 3 }] }],
  '/briefs/issues': [{
    id: 5, edition_id: 2, name: 'Morning', made_at: new Date(Date.now() - 20 * 60_000).toISOString(), model_calls: 4,
    top: [story(1, 'Stock Futures Rally as Dust Settles After AI-Driven Selloff', 'WSJ', { summary: 'Futures rose after a sharp fall driven by fears about AI spending.', headline_only: false, outlets: ['WSJ', 'Barron\'s', 'Breakingviews'] }), ECONOMY[2]!],
    sections: [
      { kind: 'news', topic_id: 1, name: 'Economy and markets', category: 'Business', stories: ECONOMY, as_of: new Date(Date.now() - 2 * 60_000).toISOString() },
      { kind: 'news', topic_id: 2, name: 'Technology', category: 'Technology', stories: ECONOMY.slice(0, 5), as_of: new Date(Date.now() - 2 * 60_000).toISOString() },
      { kind: 'news', topic_id: 3, name: 'UK politics', category: 'Politics', stories: ECONOMY.slice(0, 2), as_of: new Date(Date.now() - 2 * 60_000).toISOString() },
    ],
    home: [
      { id: 'radio_open_or_weak_ap', count: 1, words: 'Confirmed access points of yours that are open or use an outdated protection (open, WEP or WPA).', level: 'critical' },
      { id: 'network_not_marked_mine', count: 2, words: 'Devices on your network that you have not marked as yours.', level: 'check' },
      { id: 'network_online', count: 9, words: 'Devices the network sees right now.', level: 'info' },
    ],
    watches: [
      { watch: 'AI news', new: 2, headline: 'DeepSeek V4.1-Flash is still the latest model release it knows.', summary: 'Two new posts since the last edition.', link: 'https://example.com/a' },
      { watch: 'Prices', new: 0, problems: ['A Telegram channel has no public preview, so it cannot be read.'] },
    ],
  }],
}

// A brief with everything in it: the weather ahead, the day, a story that changed since the last brief and who else reported the lead. Fixed clock times, so the
// drawing does not depend on when the check runs.
const at = (i: number): string => new Date(Date.UTC(2026, 10, 26, 7 + i)).toISOString()
const HOURS = ['partly_cloudy', 'cloudy', 'rain', 'rain', 'showers', 'cloudy', 'partly_cloudy', 'clear', 'clear', 'cloudy', 'cloudy', 'clear'].map((condition, i) => ({
  time: at(i), condition, night: i > 9, has_temperature: true, temperature: [4, 5, 6, 6, 7, 8, 9, 9, 8, 7, 5, 4][i], has_feels_like: true, feels_like: [0, 1, 2, 2, 4, 5, 6, 6, 5, 4, 2, 1][i],
  has_rain_chance: true, rain_chance: [5, 20, 70, 85, 55, 20, 10, 0, 0, 5, 10, 5][i], has_wind: true, wind_kmh: 12 + i,
}))
const WEATHER_DAYS = ['cloudy', 'rain', 'clear', 'snow', 'fog'].map((condition, i) => ({ date: `2026-11-${26 + i}`, condition, has_high: true, high: 9 - i, has_low: true, low: 3 - i, sunrise: '2026-11-26T07:50:00Z', sunset: '2026-11-26T16:10:00Z' }))
const FULL_ISSUE = {
  ...EDITION_ANSWERS['/briefs/issues'][0]!,
  weather: { view: { place: 'Bristol, England, United Kingdom', attribution: 'Weather data by Open-Meteo', hours: HOURS, days: WEATHER_DAYS } },
  day: { items: [{ clock: '09:30', title: 'Dentist' }, { clock: '14:00', title: 'Call the garage' }] },
  top: [
    { ...EDITION_ANSWERS['/briefs/issues'][0]!.top[0]!, reports: [{ outlet: 'WSJ', title: 'Stock futures rally', link: 'https://example.com/w' }, { outlet: "Barron's", title: 'Markets steady after a rout', link: 'https://example.com/b' }] },
    { ...ECONOMY[2]!, update: true, headline_only: false, summary: 'Ministers met to agree a response.', before: { headline: 'Asia markets open lower', at: new Date(Date.now() - 24 * 3_600_000).toISOString() } },
  ],
}

// The page asks for the brief it shows by id.
Object.assign(EDITION_ANSWERS, { '/briefs/issues/5': EDITION_ANSWERS['/briefs/issues'][0] })

// A phone starts with the forecast folded away until the now row is pressed; a wider screen shows it and has nothing to press.
async function openForecastOnAPhone(page: Page, project: string) {
  const toggle = page.locator('[data-test="weather-toggle"]')
  if (project !== 'mobile') return expect(toggle).toBeHidden()
  await expect(page.locator('[data-test="weather-sky"]')).toBeHidden()
  await toggle.evaluate((el) => el.scrollIntoView({ block: 'center' })) // clear of the bar at the foot of a phone
  await expectTapArea(toggle)
  await toggle.click()
}

test('a full brief: the minute first, then the weather over one horizon, then the news', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...EDITION_ANSWERS, '/briefs/issues': [FULL_ISSUE], '/briefs/issues/5': FULL_ISSUE } })
  await page.goto(READER)
  const [minute, sky, lead] = [page.locator('[data-test="minute"]'), page.locator('[data-test="weather-sky"]'), page.locator('[data-test="lead-story"]')]
  await expect(minute.locator('a')).toHaveCount(3)
  await openForecastOnAPhone(page, testInfo.project.name)
  await expect(sky).toBeVisible()
  const tops = await Promise.all([minute, sky, lead].map(async (l) => (await l.boundingBox())!.y))
  expect(tops).toEqual([...tops].sort((a, b) => a - b))
  await expect(page.locator('[data-test="story-before"]')).toContainText('Asia markets open lower')
  await page.locator('[data-test="story-reports"] summary').first().click()
  await expect(page.locator('[data-test="story-reports"]').first()).toContainText('Markets steady after a rout')
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'edition-full', true)
  await page.evaluate(() => { document.documentElement.setAttribute('data-theme', 'retro-paper'); document.documentElement.classList.remove('dark') })
  await lookAt(page, testInfo, 'edition-full-paper', true)
})

test('the edition page: news beside Home and Your watches on a wide screen and after it on a phone, what needs a look first at both, and sections that stay short', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: EDITION_ANSWERS })
  await page.goto(READER)
  const main = page.locator('[data-test="edition-main"]')
  const side = page.locator('[data-test="edition-side"]')
  await expect(main).toBeVisible()
  await expect(side.locator('[data-test="home-block"]')).toBeVisible()
  await expect(side.locator('[data-test="watches-block"]')).toBeVisible()
  const mobile = testInfo.project.name === 'mobile'
  const [m, s] = [await main.boundingBox(), await side.boundingBox()]
  expect(m && s).toBeTruthy()
  if (mobile) {
    expect(s!.y, 'the side column follows the news').toBeGreaterThan(m!.y + m!.height - 1)
    expect(Math.abs(s!.width - m!.width)).toBeLessThanOrEqual(1)
    // The head is short: the dashboard's title, its tabs and the Brief and Feed sub-tabs, then the masthead (ADR-0089; the Newsroom page's head was 270 px).
    await page.evaluate(() => window.scrollTo(0, 0))
    await expect(page.locator('.route-enter-active')).toHaveCount(0) // measured after the page has slid in
    await expectTapArea(page.locator('[data-test="brief-more"]'))
    const [title, headline] = [await page.getByRole('heading', { name: 'Dashboard', level: 1 }).boundingBox(), await page.locator('[data-test="brief-attention"]').boundingBox()]
    expect(headline!.y - title!.y).toBeLessThan(360)
  } else {
    expect(s!.x, 'the side column sits to the right').toBeGreaterThan(m!.x + m!.width - 1)
    expect(Math.abs(s!.y - m!.y)).toBeLessThanOrEqual(2)
    expect(s!.width).toBeGreaterThan(280)
  }
  // What needs a look is above the news at both widths.
  expect((await page.locator('[data-test="brief-attention"]').boundingBox())!.y).toBeLessThan(m!.y)
  // The two top stories are not repeated in their section; it keeps its other five, all headlines only, and shows four in a list.
  const economy = page.locator('section[aria-label="Economy and markets"]')
  await expect(economy.locator('[data-test="headline-row"]')).toHaveCount(4)
  await economy.getByRole('button', { name: 'Show 1 more' }).click()
  await expect(economy.locator('[data-test="headline-row"]')).toHaveCount(5)
  await expect(economy).not.toContainText('Asia AI rout puts governments in a bind')
  await expect(economy).not.toContainText('Headline only')
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'edition', true)
})

// The art after dark: the hours flagged dark carry a moon, the light ones a sun, and rain falls in the hours that have it. (The sun-time rule is unit-tested.) The zone and locale are fixed so the clock labels do not move with the machine running the check.
test.describe('the weather band after dark', () => {
  test.use({ timezoneId: 'Europe/London', locale: 'en-GB' })
  const hour = (t: string, condition: string, over: Record<string, unknown> = {}) => ({ time: `2026-11-26T${t}:00Z`, condition, has_temperature: true, temperature: 6, has_rain_chance: true, rain_chance: 10, ...over })
  test('draws a moon over the dark hours and rain in the hours that have it', async ({ page }, testInfo) => {
    const issue = { ...(EDITION_ANSWERS['/briefs/issues'][0] as object), weather: { view: { place: 'Bristol, England, United Kingdom', attribution: 'Weather data by Open-Meteo', hours: [
      hour('22:00', 'clear', { night: true }), hour('23:00', 'partly_cloudy', { night: true }), hour('00:00', 'showers', { night: true, rain_chance: 50 }), hour('01:00', 'rain', { night: true, rain_chance: 80 }), hour('07:00', 'clear'), hour('08:00', 'partly_cloudy'),
    ] } } }
    await mockAdminApi(page, { answers: { ...EDITION_ANSWERS, '/briefs/issues': [issue], '/briefs/issues/5': issue } })
    await page.goto(READER)
    const band = page.locator('[data-test="weather-block"]')
    await expect(band).toBeVisible()
    await openForecastOnAPhone(page, testInfo.project.name)
    await expect(band.locator('[data-test="weather-sky"] [data-test="moon"]')).toHaveCount(3) // clear, part cloud and showers; steady rain hides it
    await expect(band.locator('[data-test="weather-now"] [data-test="moon"]')).toHaveCount(1)
    await expect(band.locator('[data-test="weather-hour"]')).toHaveCount(6)
    await page.evaluate(() => document.fonts.ready)
    await band.evaluate((el) => el.scrollIntoView({ block: 'center' })) // clear of the bar at the foot of a phone
    await expect(band).toHaveScreenshot('newsroom-weather-night.png')
  })
})

// The model use block under Home: folded to one line with a small trend, then open into the week and today's models. Aligned inside its column on a phone and a
// wide screen, nothing scrolls sideways, and long model names wrap instead of pushing the call count off the card.
test('the model use block opens into the week and today by model, and stays inside its column', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: EDITION_ANSWERS })
  await page.goto(READER)
  const block = page.locator('[data-test="model-use-block"]')
  await expect(block).toBeVisible()
  await expect(block.locator('[data-test="model-use-total"]')).toHaveText('252 calls today')
  await expect(block.locator('[data-test="model-use-body"]')).toHaveCount(0)
  await lookAt(block, testInfo, 'model-use-folded')
  await block.locator('[data-test="model-use-toggle"]').click()
  await expect(block.locator('[data-test="model-use-column"]')).toHaveCount(7)
  await expect(block.locator('[data-test="model-use-row"]')).toHaveCount(5)
  await expect(block.locator('[data-test="model-use-hour"]')).toHaveCount(24)
  const [card, chart] = [await block.boundingBox(), await block.locator('[data-test="model-use-chart"]').boundingBox()]
  expect(card && chart).toBeTruthy()
  expect(chart!.x).toBeGreaterThanOrEqual(card!.x)
  expect(chart!.x + chart!.width).toBeLessThanOrEqual(card!.x + card!.width + 1)
  for (const row of await block.locator('[data-test="model-use-row"]').all()) {
    const box = await row.boundingBox()
    expect(box!.x + box!.width, 'a row stays inside the card').toBeLessThanOrEqual(card!.x + card!.width + 1)
  }
  await expectNoSidewaysScroll(page)
  await lookAt(block, testInfo, 'model-use-open')
})

// The edition page in every theme and in print: nothing scrolls sideways, the masthead counts outlets, a source problem shows its fix, and printing hides the buttons.
const PRESETS = ['retro-dark', 'retro-dark-soft', 'retro-dark-lifted', 'retro-midnight', 'retro-forest', 'retro-plum', 'retro-paper', 'retro-paper-cool', 'retro-sand', 'slate', 'aurora', 'dusk', 'ember', 'abyss', 'porcelain', 'sage', 'dawn', 'lagoon', 'blueprint', 'phosphor', 'hothouse', 'claret', 'fig', 'neon', 'riso', 'butter', 'pool']
const PROBLEM_ISSUE = {
  ...EDITION_ANSWERS['/briefs/issues'][0]!, outlets_read: 38,
  sections: EDITION_ANSWERS['/briefs/issues'][0]!.sections.map((sec, i) => (i === 0 ? { ...sec, problems: ['News: Greece: internal: the server did not answer with HTTP 200'] } : sec)),
}
const EARLIER = { ...PROBLEM_ISSUE, id: 4, made_at: new Date(Date.now() - 26 * 3_600_000).toISOString() }

test('the edition page in every theme and in print', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...EDITION_ANSWERS, '/briefs/issues': [PROBLEM_ISSUE, EARLIER], '/briefs/issues/5': PROBLEM_ISSUE, '/briefs/issues/4': EARLIER } })
  await page.goto(READER)
  await expect(page.locator('[data-test="edition"]')).toBeVisible()
  await expect(page.locator('[data-test="masthead"]')).toBeVisible()
  await expect(page.locator('[data-test="dateline"]', { hasText: 'read from 38 outlets' })).toBeVisible()
  await expect(page.locator('[data-test="problems-fix"]').first()).toBeVisible()
  await expect(page.locator('[data-test="dateline"] [data-test="earlier-briefs"] select')).toBeVisible()
  for (const preset of PRESETS) {
    await page.evaluate((id) => document.documentElement.setAttribute('data-theme', id), preset)
    await expectNoSidewaysScroll(page)
    await lookAt(page, testInfo, `edition-${preset}`, true)
  }
  await page.emulateMedia({ media: 'print' })
  await expect(page.locator('[data-test="problems-open-setup"]').first()).toBeHidden()
  await expect(page.locator('[data-test="earlier-briefs"]')).toBeHidden()
  await expect(page.locator('#app-sidebar')).toBeHidden()
  await expect(page.locator('[data-test="board-tab"]').first()).toBeHidden() // the dashboard's tabs and head do not print with the brief
  await expect(page.locator('[data-test="sub-tab"]').first()).toBeHidden()
  await expect(page.locator('[data-test="brief-more"]')).toBeHidden()
  await expect(page.locator('[data-test="dateline"]')).toContainText(String(new Date().getFullYear())) // the date prints in place of the picker
  await expect(page.locator('[data-test="index-row"]')).toBeHidden()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'edition-print', true)
})

// The dashboard: Home carries a short Today card, the Newsroom tab a dot while the brief is unread, and the tab itself is the reader (ADR-0089).
const issueOf = EDITION_ANSWERS['/briefs/issues'][0]!
const LATEST = (read: boolean) => [{ edition_id: 2, name: 'Morning', issue_id: 5, made_at: issueOf.made_at, read }]
const dashboardAnswers = (read: boolean) => ({ ...EDITION_ANSWERS, '/stacks': STACKS_WITH_NEWSROOM, '/dashboard': { boards: [] }, '/briefs/latest': LATEST(read), '/briefs/issues/5': issueOf })

test('the dashboard: Home carries a short Today card and the Newsroom tab a dot while the brief is unread; Read opens the brief on the Newsroom tab and reads it', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: dashboardAnswers(false) })
  const asked: string[] = []
  // The server keeps what was read: once it is told, it answers "read".
  await page.route('**/briefs/latest', (route) => route.fulfill({ json: LATEST(asked.length > 0) }))
  page.on('request', (r) => { if (r.method() === 'POST' && r.url().includes('/briefs/issues/')) asked.push(new URL(r.url()).pathname) })
  await page.goto('dashboard')
  const card = page.locator('[data-test="today-card"]')
  await expect(card).toBeVisible()
  await expect(card.locator('[data-test="brief-attention"]')).toBeVisible()
  await expect(page.locator('[data-test="board-tab-dot"]')).toHaveCount(1)
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'dashboard-today', true)
  await card.locator('[data-test="today-open"]').click()
  await expect(page).toHaveURL(/dashboard\?board=newsroom&edition=2/)
  await expect(page.locator('[data-test="edition"]')).toBeVisible()
  await expect(page.locator('[data-test="sub-tab"]')).toHaveText(['Brief', 'Feed'])
  await expect.poll(() => asked.length).toBeGreaterThan(0)
  expect(asked[0]).toMatch(/\/briefs\/issues\/5\/read$/)
  await expect(page.locator('[data-test="board-tab-dot"]')).toHaveCount(0)
  if (testInfo.project.name === 'mobile') {
    await page.locator('[data-test="brief-more"]').first().click() // no room for the link beside the editions: it is in the menu
    await expect(page.locator('[data-test="brief-setup-item"]')).toBeVisible()
    await page.keyboard.press('Escape')
  } else await expect(page.locator('[data-test="brief-setup"]')).toHaveAttribute('href', /\/newsroom\/following\?kind=brief$/)
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'dashboard-reader', true)
})

test('the dashboard cards: the weather over one horizon, the brief as a front page and the newest finds, side by side', async ({ page }, testInfo) => {
  const reading = {
    state: 'ok', place: 'Bristol, England', attribution: 'Weather data by Open-Meteo',
    hours: HOURS.map((h) => ({ time: h.time, condition: h.condition, night: h.night, temperature: h.temperature, feels_like: h.feels_like, rain_chance: h.rain_chance, wind_kmh: h.wind_kmh })),
    days: WEATHER_DAYS.map((d) => ({ date: d.date, condition: d.condition, high: d.high, low: d.low, sunrise: d.sunrise, sunset: d.sunset })),
  }
  const board = { id: 'home', name: 'Home', cards: [{ id: 'weather', cols: 12, rows: 1 }, { id: 'newsroom-today', cols: 6, rows: 1 }, { id: 'newsroom-latest', cols: 6, rows: 1 }, { id: 'newsroom-brief', cols: 12, rows: 1 }] }
  await mockAdminApi(page, { answers: { ...dashboardAnswers(false), ...ALERT_ANSWERS, '/dashboard': { boards: [board] }, '/weather/reading': reading, '/weather': reading, '/briefs/issues/5': FULL_ISSUE } })
  await page.goto('dashboard')
  await expect(page.locator('[data-test="weather-card"] [data-test="weather-sky"]')).toBeVisible()
  await expect(page.locator('[data-test="today-card"] [data-test="weather-line"]')).toBeVisible()
  await expect(page.locator('[data-test="newsroom-card"] [data-test="newsroom-headline"]')).toHaveCount(2)
  await expect(page.locator('[data-test="brief-card-lead"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'dashboard-cards', true)
})

test('the dashboard: no dot once the brief is read', async ({ page }) => {
  await mockAdminApi(page, { answers: dashboardAnswers(true) })
  await page.goto('dashboard')
  await expect(page.locator('[data-test="today-card"]')).toBeVisible()
  await expect(page.locator('[data-test="board-tab-dot"]')).toHaveCount(0)
})

// The Follow form, opened from a story with its words, and a story's own actions: both fit the screen at either width.
test('a story can be tuned or followed, and the Follow form fits the screen', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...EDITION_ANSWERS, '/briefs/topics': TOPICS.map((t) => ({ ...t, id: t.id })), '/newsroom/sources/lookup': { found: true, sample: [{ title: 'Futures rise again' }], choices: [] } } })
  await page.goto(READER)
  const lead = page.locator('[data-test="lead-story"]')
  // One ⋯ beside the story at every width; a finger-sized target on a phone.
  const phone = testInfo.project.name === 'mobile'
  const pick = async (label: string) => {
    await lead.locator('[data-test="story-menu"]').click()
    await page.getByRole('dialog', { name: 'More for this story' }).getByRole('button', { name: label }).click()
  }
  if (phone) {
    await lead.locator('[data-test="story-menu"]').evaluate((el) => el.scrollIntoView({ block: 'center' })) // clear of the bar at the foot of the page
    await expectTapArea(lead.locator('[data-test="story-menu"]'))
    // The ⋯ never rises above its own line, so it cannot cover the headline link, even on a story with no summary.
    const menuTop = (await lead.locator('[data-test="story-menu"]').boundingBox())!.y
    const lineTop = (await lead.locator('[data-test="coverage"]').locator('xpath=..').boundingBox())!.y
    expect(menuTop).toBeGreaterThanOrEqual(lineTop - 1)
  }
  await pick('Less like this')
  await expect(lead.locator('[data-test="story-tune"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'story-tune')
  await pick('Follow this story')
  await expect(page).toHaveURL(/newsroom\/following\?kind=alerts&follow=/)
  await expect(page.locator('[data-test="follow-form"]')).toBeVisible()
  await expect(page.locator('[data-test="follow-preview-list"]')).toContainText('Futures rise again')
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'follow-form', true)
})

// The feed: every alert says "Not for me" in words with a finger-sized target, "Set up the feed" leads to the watches, and the watch form lists what the
// watch learned from the owner. The data is invented; the shape is the server's.
const ALERT_WATCH = {
  id: 1, name: 'AI news', interval: '1h0m0s', max_age: '72h0m0s', enabled: true, look_for: 'New model releases', last_status: 'nothing_new',
  sources: [{ kind: 'telegram', target: 'aipost' }], examples: { want: ['Qwen4 released with open weights'], skip: ['OpenAI: AGIpilled people be like', 'ClaudeAI: $500 in promo credits each week'] },
}
const alert = (id: number, headline: string) => ({ id, watch_id: 1, at: new Date().toISOString(), source: 'telegram aipost', title: headline, headline, link: `https://t.me/aipost/${id}` })
const ALERT_ANSWERS = {
  '/newsroom/watches': [ALERT_WATCH],
  '/newsroom/feed': [{ day: '2026-11-25', label: 'Today', updates: 2, unread: 1, watches: [{ watch_id: 1, watch: 'AI news', updates: 2, unread: 1, current: alert(2, 'A user says Fable 5.2 Medium reached a 2730 chess rating'), earlier: [{ ...alert(1, 'Baidu opens the weights of ERNIE 5.5 Flash Preview'), read: true }] }] }],
  '/newsroom/feed/unread': { count: 1, left_out: 3 },
}

test('the feed offers "Not for me" with a finger-sized target, and the watch form lists what the watch learned', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...ALERT_ANSWERS, ...ON_DASHBOARD } })
  await page.goto(FEED)
  const notForMe = page.locator('[data-test="not-for-me"]').first()
  await expect(notForMe).toBeVisible()
  // The finger-sized area is the phone's: the button is 44 px high only below the md breakpoint (NewsroomEntryItem.vue), a desktop pointer needs no more.
  if (testInfo.project.name === 'mobile') await expectTapArea(notForMe)
  // Its word starts where the headline starts, not indented by the button's padding.
  const headline = page.locator('[data-test="newsroom-feed-view"] article a').first()
  const word = await notForMe.evaluate((el) => { const r = document.createRange(); r.selectNodeContents(el); return r.getBoundingClientRect().x })
  expect(Math.abs(word - (await headline.boundingBox())!.x)).toBeLessThanOrEqual(2)
  // On a phone the feed-wide actions are one ⋯ beside the period, so the filters are two short lines, not three.
  if (testInfo.project.name === 'mobile') {
    await expect(page.locator('[data-test="feed-actions"]')).toBeHidden()
    const more = page.locator('[data-test="feed-more"]')
    await expectTapArea(more)
    const period = await page.getByRole('radiogroup', { name: 'Show a period' }).boundingBox()
    const menu = await more.boundingBox()
    expect(Math.abs(period!.y + period!.height / 2 - (menu!.y + menu!.height / 2))).toBeLessThanOrEqual(4)
    await more.click()
    await expect(page.getByRole('dialog', { name: 'More for the feed' }).getByRole('button', { name: 'Mark all read' })).toBeVisible()
    await page.getByRole('button', { name: 'Close more for the feed' }).click()
  } else {
    await expect(page.locator('[data-test="feed-more"]')).toBeHidden()
  }
  await expect(page.locator('[data-test="alerts-setup"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'alerts', true)
  await page.locator('[data-test="alerts-setup"]').click()
  await expect(page.locator('[data-test="new-watch"]')).toBeVisible()
  await expect(page.locator('[data-test="following-read"]')).toHaveText(/Open the feed/)
  // The kind switch, New watch and the read link keep one line at both widths (on a phone New watch is its + alone, named in words).
  await expect(page.getByRole('button', { name: 'New watch' })).toBeVisible()
  const [kindBox, readBox] = [await page.getByRole('radiogroup', { name: 'What you follow' }).boundingBox(), await page.locator('[data-test="following-read"]').boundingBox()]
  expect(Math.abs(kindBox!.y + kindBox!.height / 2 - (readBox!.y + readBox!.height / 2))).toBeLessThanOrEqual(6)
  await page.getByRole('button', { name: 'Edit' }).click()
  const learned = page.locator('[data-test="watch-examples"]')
  await expect(learned).toContainText('OpenAI: AGIpilled people be like')
  await expectNoSidewaysScroll(page)
  await lookAt(learned, testInfo, 'watch-examples')
})

// A phone's Following tab: the topic box says what it wants in full (not cut at the edge), and a followed watch keeps Check now and Edit in view with
// Delete behind a ⋯ that is a finger-sized target.
test('Following on a phone: the topic placeholder fits, and a watch holds Delete behind a ⋯', async ({ page }, testInfo) => {
  const watch = { id: 1, name: 'AI news', interval: '1h0m0s', max_age: '72h0m0s', enabled: true, look_for: 'New model releases', last_status: 'nothing_new', channel: '', sources: [{ kind: 'telegram', target: 'aipost' }], examples: { want: [], skip: [] } }
  await mockAdminApi(page, { answers: { ...ANSWERS, ...ON_DASHBOARD, '/briefs/topics': TOPICS, '/newsroom/watches': [watch], '/newsroom/feed': [], '/newsroom/feed/unread': { count: 0, left_out: 0 } } })
  await page.goto('newsroom/following')
  const box = page.locator('[data-test="add-topic-input"]').first()
  await expect(box).toBeVisible()
  const fits = await box.evaluate((el: HTMLInputElement) => {
    const s = getComputedStyle(el)
    const ctx = document.createElement('canvas').getContext('2d')!
    ctx.font = `${s.fontStyle} ${s.fontWeight} ${s.fontSize} ${s.fontFamily}`
    return ctx.measureText(el.placeholder).width <= el.clientWidth - parseFloat(s.paddingLeft) - parseFloat(s.paddingRight)
  })
  expect(fits, 'the whole placeholder is visible').toBe(true)
  await expectNoSidewaysScroll(page)
  await page.getByText('Feed watches', { exact: true }).first().click()
  const row = page.locator('[data-test="watch-more"]')
  await expect(row).toBeVisible()
  await expect(page.getByRole('button', { name: 'Delete', exact: true })).toHaveCount(0)
  if (testInfo.project.name === 'mobile') await expectTapArea(row)
  await lookAt(page, testInfo, 'following-watch-row', true)
  await row.click()
  await expect(page.locator('[data-test="watch-delete"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
})

const LIGHT = ['retro-paper', 'retro-paper-cool', 'retro-sand', 'porcelain', 'sage', 'dawn', 'lagoon', 'riso', 'butter', 'pool']
// The line art takes its colours from the theme in use: its ink and its accent are seen on the panel in every theme, and a chosen accent counts too.
test('the weather art is seen in the colours of every theme', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'desktop', 'colours do not depend on the width')
  await mockAdminApi(page, { answers: { ...EDITION_ANSWERS, '/briefs/issues': [FULL_ISSUE], '/briefs/issues/5': FULL_ISSUE } })
  await page.goto(READER)
  await expect(page.locator('[data-test="weather-sky"]')).toBeVisible()
  const themes = [...PRESETS.map((id) => ({ name: id, id, dark: !LIGHT.includes(id), brand: '' })), { name: 'a green accent', id: 'retro-dark-soft', dark: true, brand: '90 200 120' }]
  const seen = await page.evaluate((list) => {
    const root = document.documentElement
    const brush = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!
    const probe = document.createElement('i')
    document.querySelector('[data-test="weather-block"]')!.append(probe)
    const light = (colour: string): number => {
      probe.style.color = colour
      brush.fillStyle = getComputedStyle(probe).color
      brush.fillRect(0, 0, 1, 1)
      const [r, g, b] = [...brush.getImageData(0, 0, 1, 1).data].map((c) => (c / 255 <= 0.03928 ? c / 255 / 12.92 : ((c / 255 + 0.055) / 1.055) ** 2.4))
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
    }
    const contrast = (a: string, b: string): number => {
      const [x, y] = [light(a), light(b)]
      return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
    }
    return list.map(({ name, id, dark, brand }) => {
      root.dataset.theme = id
      root.classList.toggle('dark', dark)
      if (brand) root.style.setProperty('--accent-brand', brand)
      const panel = 'rgb(var(--surface-raised))'
      return { name, ink: contrast('rgb(var(--text-secondary))', panel), accent: contrast('rgb(var(--accent-brand))', panel) }
    })
  }, themes)
  for (const s of seen) {
    expect(s.ink, `${s.name}: the lines on the panel`).toBeGreaterThan(3)
    expect(s.accent, `${s.name}: the moon and the rain on the panel`).toBeGreaterThan(2)
  }
})
