import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'
import { lookAt } from './support/adminApi'
import { frameOf, openCube, openLab } from './support/lab'
import { LAB_BROWSER } from './support/labBrowser'

// Scenes a model wrote for the owner (2026-12-30), kept as alarms: each runs with the library as it is, so that a change which breaks a saved
// experiment is seen here and not by the owner. None of them says anything about where or who it is.
test.use({ launchOptions: LAB_BROWSER })

const SCENES = ['dam', 'tsunami', 'quake', 'forest-fire', 'nuclear', 'river', 'volcano']
const RUNS_MS = 12_000
/**
 * What each scene is for, asked of the scene itself: `go` starts its event where it waits for one, and `holds` is true once the event has done its work.
 * Both are written in front of the page's own `onRestart`, where all it made can be named. `calm` is what must be so from the start.
 */
const HOLDS: Record<string, { calm?: string; go?: string; holds: string }> = {
  dam: {
    // Its lake was filled under the ground, and there was no water at all. Its village was made under the valley floor, with only its roofs to be seen.
    calm: 'sea.depthAt((LAKE_START + lakeEnd) / 2, lakeZCenter) > 1 && city.group.position.y >= land.heightAt(0, 0) - 0.1',
    go: 'breakDam()',
    holds: 'houses().some((b) => sea.depthAt(b.x + city.group.position.x, b.z + city.group.position.z) > 0.1)',
  },
  // Some ground over the sea is wet as the page is built, so the wave has to wet places that were dry: 50 of them at once, 20 apart, over the whole island. Its middle alone was
  // asked about before, which no wave reaches: what held there were single squares of water that bounced in its gorges two minutes after (ADR-0219).
  tsunami: { go: 'sendWave()', holds: 'asked_wetted !== null && asked_coast().filter((at) => !asked_wetted.has(at)).length > 50' },
  quake: { go: 'startQuake()', holds: 'houses().some((b, i) => b.height < stood[i])' },
  'forest-fire': { holds: 'land.burning > 0' },
  nuclear: { go: 'strike.go()', holds: 'houses().filter((b, i) => b.height < stood[i]).length > 10' },
  river: { holds: 'grid((x, z) => sea.depthAt(x, z) > 0.3)' },
  volcano: { holds: 'grid((x, z) => lava.depthAt(x, z) > 0.05 && lava.heatAt(x, z) > 0.3)' },
}
/** The script that asks: `grid` looks over the middle of the scene, `stood` is how high the city's houses were before anything happened. */
function probeOf({ calm = 'true', go = '', holds }: (typeof HOLDS)[string]) {
  return `const grid = (f) => { for (let x = -200; x <= 200; x += 4) for (let z = -200; z <= 200; z += 4) if (f(x, z)) return true; return false }
  let stood = []
  let asked_wetted = null
  const asked_flooded = (x, z) => land.heightAt(x, z) > 0.2 && sea.depthAt(x, z) > 0.05
  const asked_coast = () => { const wet = []; for (let x = -1000; x <= 1000; x += 20) for (let z = -1000; z <= 1000; z += 20) if (asked_flooded(x, z)) wet.push(x + ' ' + z); return wet }
  const houses = () => stage.scene.userData.city?.standing ?? []
  globalThis.calm = () => ${calm}
  globalThis.go = () => { if (typeof sea !== 'undefined' && typeof land !== 'undefined') asked_wetted = new Set(asked_coast()); stood = houses().map((b) => b.height); ${go} }
  globalThis.holds = () => ${holds}
  `
}

// One after another: they are whole worlds, and seven at once starve every other spec.
test.describe.configure({ mode: 'default' })

for (const name of SCENES) {
  test(`the saved ${name} scene runs without an error and does what it is for`, async ({ page }, info) => {
    test.skip(info.project.name !== 'desktop', 'the library is the same on a phone, and these are heavy')
    test.setTimeout(HOLDS[name]!.go ? 600_000 : 240_000)
    const errors: string[] = []
    page.on('pageerror', (e) => errors.push(e.message))
    page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text().slice(0, 300)) })
    const code = readFileSync(fileURLToPath(new URL(`./fixtures/lab-scenes/${name}.html`, import.meta.url)), 'utf8')
    const asked = HOLDS[name]!
    expect(code).toContain('onRestart(')
    await openLab(page, code.replace('onRestart(', () => `${probeOf(asked)}onRestart(`))
    await openCube(page)
    const frame = frameOf(page)
    await expect.poll(() => frame.evaluate('calm()'), { timeout: 30_000 }).toBe(true)
    // An event that the page waits to be told of has not done its work before it is started.
    if (asked.go) expect(await frame.evaluate('holds()')).toBe(false)
    await frame.evaluate('go()')
    // Four times as fast while it is waited for: a wave takes its time to cross a sea.
    if (asked.go) await page.locator('[data-test="lab-speed-choice"]').selectOption('4')
    await page.waitForTimeout(RUNS_MS)
    await lookAt(page, info, `lab-scene-${name}`)
    await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
    expect(errors).toEqual([])
    // The frame's clock runs slowly in a browser without a graphics chip.
    await expect.poll(() => frame.evaluate('holds()'), { timeout: asked.go ? 420_000 : 120_000, intervals: [2000] }).toBe(true)
  })
}
