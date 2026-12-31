import { expect, test } from '@playwright/test'
import { CUBE, frameOf, openCube, openLab } from './support/lab'
import { LAB_BROWSER } from './support/labBrowser'

test.use({ launchOptions: LAB_BROWSER })

// The frame may load nothing, and a photograph that cannot be read changes nothing without a word: only the frame itself can say it was read.
test('the grain of the photographs is read inside the frame', async ({ page }) => {
  await openLab(page, CUBE)
  await openCube(page)
  const values = await frameOf(page).evaluate(() => new Promise<number>((done) => {
    const { labPhotos } = globalThis as unknown as { labPhotos: { when(name: string, use: (grain: Float32Array) => void): void } }
    labPhotos.when('stone', (grain) => done(new Set(grain).size))
  }))
  expect(values).toBeGreaterThan(100)
})
