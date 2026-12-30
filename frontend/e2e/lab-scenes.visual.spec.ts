import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'
import { lookAt } from './support/adminApi'
import { frameOf, openCube, openLab } from './support/lab'

// Scenes a model wrote for the owner (2026-12-30), kept as alarms: each runs with the library as it is, so that a change which breaks a saved
// experiment is seen here and not by the owner. None of them says anything about where or who it is.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights'] } })

const SCENES = ['dam', 'tsunami', 'quake', 'forest-fire', 'nuclear', 'river', 'volcano']
const RUNS_MS = 12_000
/** What a scene's own report was about, asked of the scene itself. */
const HOLDS: Record<string, string> = {
  // Its lake was filled under the ground, and there was no water at all. Its village was made under the valley floor, with only its roofs to be seen.
  dam: 'sea.depthAt((LAKE_START + lakeEnd) / 2, lakeZCenter) > 1 && city.group.position.y >= land.heightAt(0, 0) - 0.1',
}

// One after another: they are whole worlds, and seven at once starve every other spec.
test.describe.configure({ mode: 'default' })

for (const name of SCENES) {
  test(`the saved ${name} scene runs without an error`, async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the library is the same on a phone, and these are heavy')
    test.setTimeout(180_000)
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text().slice(0, 300)) })
    const code = readFileSync(fileURLToPath(new URL(`./fixtures/lab-scenes/${name}.html`, import.meta.url)), 'utf8')
    const probe = HOLDS[name] ? `globalThis.holds = () => ${HOLDS[name]}\n</script>` : '</script>'
    await openLab(page, code.replace('</script>', () => probe))
    await openCube(page)
    await page.waitForTimeout(RUNS_MS)
    await lookAt(page, info, `lab-scene-${name}`)
    await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
    expect(errors).toEqual([])
    if (HOLDS[name]) expect(await frameOf(page).evaluate('holds()')).toBe(true)
  })
}
