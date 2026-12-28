import { expect, type Page, test } from '@playwright/test'
import { openLab, openStill } from './support/lab'

// The shade where things meet, on a picture that stands still (ADR-0207). It is drawn only by a real graphics card on a wide screen.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights', '--use-gl=angle', '--use-angle=gl-egl', '--enable-gpu', '--ignore-gpu-blocklist'] } })

const scene = (before: string, after: string) => `<div id="v"></div><script>${before}
const stage = stage3d(document.getElementById('v'), { height: 400 }); stage.scene.background = new THREE.Color('#8899aa')
const paint = new THREE.MeshStandardMaterial({ color: '#99aa99' })
const add = (w, h, d, x, y, z) => { const m = new THREE.Mesh(new THREE.BoxGeometry(w, h, d), paint); m.position.set(x, y, z); stage.scene.add(m) }
add(400, 1, 400, 0, -0.5, 0); add(6, 6, 6, 0, 3, 0); fx.sky(stage)
stage.camera.position.set(0, 14, 40); stage.controls.target.set(0, 3, 0)
${after}</script>`

async function picture(page: Page, before: string, after = '') {
  // The app opens the last experiment again, and the start it is opened from is then not shown.
  if (page.url() !== 'about:blank') await page.evaluate(() => localStorage.clear())
  await openLab(page, scene(before, after))
  await openStill(page)
  await page.waitForTimeout(2000)
  return (await page.locator('[data-test="widget-frame"] iframe').screenshot()).toString('base64')
}

/** Skips where no shade is drawn: on a phone, and without a graphics card. */
async function needsShade(page: Page, project: string) {
  test.skip(project !== 'desktop', 'a phone gets no shade')
  const software = await page.evaluate(() => {
    const gl = document.createElement('canvas').getContext('webgl2')
    const about = gl?.getExtension('WEBGL_debug_renderer_info')
    return !gl || !about || /swiftshader|llvmpipe|software/i.test(String(gl.getParameter(about.UNMASKED_RENDERER_WEBGL)))
  })
  test.skip(software, 'drawn without a graphics card, which gets no shade')
}

/** How much darker the shaded picture is: the worst of the open ground far off and to the sides, and the most anywhere in the middle. */
const compare = (page: Page, plain: string, shaded: string) => page.evaluate(async ([a, b]) => {
    const read = async (png: string) => {
      const image = await createImageBitmap(await (await fetch(`data:image/png;base64,${png}`)).blob())
      const canvas = new OffscreenCanvas(image.width, image.height)
      const draw = canvas.getContext('2d')!
      draw.drawImage(image, 0, 0)
      return draw.getImageData(0, 0, image.width, image.height)
    }
    const [plain, shaded] = [await read(a!), await read(b!)]
    const mean = (left: number, top: number, right: number, bottom: number) => {
      let sum = 0, n = 0
      for (let y = Math.floor(top * plain.height); y < bottom * plain.height; y++) for (let x = Math.floor(left * plain.width); x < right * plain.width; x++, n++) sum += plain.data[(y * plain.width + x) * 4 + 1]! - shaded.data[(y * plain.width + x) * 4 + 1]!
      return sum / n
    }
    let most = 0
    for (let y = 0.3; y < 0.9; y += 0.01) for (let x = 0.38; x < 0.62; x += 0.01) most = Math.max(most, mean(x, y, x + 0.01, y + 0.01))
    const open: number[] = []
    for (let y = 0.45; y < 0.9; y += 0.05) open.push(mean(0.05, y, 0.25, y + 0.05), mean(0.75, y, 0.95, y + 0.05))
    return { open: Math.max(...open), contact: most }
  }, [plain, shaded])

test('shades where a box meets the ground, and leaves open flat ground as it was', async ({ page }, info) => {
  const plain = await picture(page, 'globalThis.labShade = undefined')
  await needsShade(page, info.project.name)
  const darker = await compare(page, plain, await picture(page, ''))
  expect(darker.open).toBeLessThan(2)
  expect(darker.contact).toBeGreaterThan(6)
})

// What the shading leaves out is still in front: a shade worked out behind it must not be laid on it.
const SCREEN = `const own = new THREE.MeshStandardMaterial({ color: '#99aa99' }); own.onBeforeCompile = () => {}
const wall = new THREE.Mesh(new THREE.BoxGeometry(30, 9, 0.5), own); wall.position.set(0, 4.5, 10); stage.scene.add(wall)`
const ROOM = `const side = new THREE.MeshStandardMaterial({ color: '#99aa99' })
const wall = new THREE.Mesh(new THREE.PlaneGeometry(30, 9), side); wall.position.set(0, 4.5, 10); wall.rotation.y = Math.PI; stage.scene.add(wall)`

for (const [name, after] of [['a thing left out of it stands', SCREEN], ['a wall seen from behind, which is not drawn, stands', ROOM]] as const) {
  test(`lays no shade where ${name} in front`, async ({ page }, info) => {
    const plain = await picture(page, 'globalThis.labShade = undefined', after)
    await needsShade(page, info.project.name)
    const shaded = await picture(page, '', after)
    const darker = await compare(page, plain, shaded)
    // The room's wall is not drawn: the box behind it is shaded as ever, and nothing else.
    if (after === SCREEN) expect(darker.contact).toBeLessThan(2)
    else expect(darker.contact).toBeGreaterThan(6)
    expect(darker.open).toBeLessThan(2)
  })
}
