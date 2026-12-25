import { fileURLToPath } from 'node:url'
import { build, type Plugin } from 'vite'

// The library of the Lab's frame (src/lab/library.ts, ADR-0188) as one text: the frame can load nothing, so the page hands it the whole script. It is built
// with Vite itself, once, when the module that holds it is first asked for, and is a chunk of its own that only an open experiment loads.

const NAME = 'virtual:frame-library'
const RESOLVED = '\0' + NAME
const ENTRY = fileURLToPath(new URL('../src/lab/library.ts', import.meta.url))

export async function buildFrameLibrary(): Promise<string> {
  const built = await build({
    configFile: false,
    publicDir: false,
    logLevel: 'warn',
    build: { write: false, minify: true, copyPublicDir: false, chunkSizeWarningLimit: 1000, lib: { entry: ENTRY, formats: ['iife'], name: 'frameLibrary' } },
  })
  for (const { output } of [built].flat() as { output: { type: string; code?: string }[] }[]) {
    const chunk = output.find((o) => o.type === 'chunk')
    if (chunk?.code) return chunk.code
  }
  throw new Error("the frame's library was not built")
}

export function frameLibrary(): Plugin {
  let text: Promise<string> | undefined
  return {
    name: 'frame-library',
    resolveId: (id) => (id === NAME ? RESOLVED : undefined),
    async load(id) {
      if (id !== RESOLVED) return undefined
      this.addWatchFile(ENTRY)
      text ??= buildFrameLibrary()
      return `export default ${JSON.stringify(await text)}`
    },
    watchChange(id) {
      if (id === ENTRY) text = undefined
    },
  }
}
