import { fileURLToPath } from 'node:url'
import { build, type Plugin } from 'vite'

// The library of the Lab's frame (src/lab, ADR-0188) as texts: the frame can load nothing, so the page hands it whole scripts. Each part is built with Vite
// itself, once, when the module that holds it is first asked for, and is a chunk of its own that only an open experiment which names it loads.

const NAME = 'virtual:frame-library/'
const RESOLVED = '\0' + NAME
const ENTRIES = { clock: 'player.ts', scene: 'library.ts', effects: 'effects.ts', land: 'landscape.ts', space: 'spacePart.ts', city: 'city.ts', craft: 'craftPart.ts', physics: 'physics.ts', code: 'codepad.ts', flat: 'flatPart.ts', inputs: 'inputsPart.ts' } as const
type Part = keyof typeof ENTRIES
const FOLDER = fileURLToPath(new URL('../src/lab/', import.meta.url))
/** The effects, the land, space, the city, the ships and the physics use the three.js of the scene's part, which the frame runs first: a second copy would not know the first one's shapes. */
const OUTSIDE: Partial<Record<Part, string[]>> = { effects: ['three'], land: ['three'], space: ['three'], city: ['three'], craft: ['three'], physics: ['three'] }

export async function buildFrameLibrary(part: Part = 'scene'): Promise<string> {
  const built = await build({
    configFile: false,
    publicDir: false,
    logLevel: 'warn',
    build: {
      write: false, minify: true, copyPublicDir: false, chunkSizeWarningLimit: 1000,
      lib: { entry: FOLDER + ENTRIES[part], formats: ['iife'], name: `frameLibrary_${part}` },
      rollupOptions: { external: OUTSIDE[part] ?? [], output: { globals: { three: 'THREE' } } },
    },
  })
  for (const { output } of [built].flat() as { output: { type: string; code?: string }[] }[]) {
    const chunk = output.find((o) => o.type === 'chunk')
    if (chunk?.code) return chunk.code
  }
  throw new Error(`the ${part} part of the frame's library was not built`)
}

export function frameLibrary(): Plugin {
  const texts = new Map<string, Promise<string>>()
  return {
    name: 'frame-library',
    resolveId: (id) => (id.startsWith(NAME) && id.slice(NAME.length) in ENTRIES ? '\0' + id : undefined),
    async load(id) {
      if (!id.startsWith(RESOLVED)) return undefined
      const part = id.slice(RESOLVED.length) as Part
      this.addWatchFile(FOLDER + ENTRIES[part])
      if (!texts.has(part)) texts.set(part, buildFrameLibrary(part))
      return `export default ${JSON.stringify(await texts.get(part))}`
    },
    watchChange(id) {
      if (id.startsWith(FOLDER)) texts.clear()
    },
  }
}
