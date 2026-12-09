import { existsSync, readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

// Every page load downloads the entry chunk: whatever src/main.ts reaches through static imports. three.js (the 3D
// scenes) is about 600 KB minified and most chats never draw one, so it must only arrive through a dynamic import().
// One static import from a module in the chat's graph once pulled all of it into the entry chunk.

const SRC = resolve(__dirname, '../..')
const ENTRY = resolve(SRC, 'main.ts')
const LAZY_ONLY = ['three']
const EXTENSIONS = ['', '.ts', '.vue', '/index.ts']
// `import x from 'y'`, `import { a } from 'y'`, `export { a } from 'y'`, `import 'y'`; not `import type`, not import().
const STATIC_IMPORT = /^\s*(?:import|export)\s+(?!type\b)(?:[^'"]*?\sfrom\s+)?['"]([^'"]+)['"]/gm

function resolveLocal(from: string, spec: string): string | null {
  const base = spec.startsWith('@/') ? resolve(SRC, spec.slice(2)) : resolve(dirname(from), spec)
  for (const ext of EXTENSIONS) {
    const file = base + ext
    if (existsSync(file) && /\.(ts|vue)$/.test(file)) return file
  }
  return null
}

/** The bare packages the entry reaches through static imports, with one path that reaches each. */
function staticPackages(): Map<string, string[]> {
  const packages = new Map<string, string[]>()
  const seen = new Set<string>()
  const queue: { file: string; path: string[] }[] = [{ file: ENTRY, path: ['main.ts'] }]
  while (queue.length) {
    const { file, path } = queue.shift()!
    if (seen.has(file)) continue
    seen.add(file)
    for (const [, spec = ''] of readFileSync(file, 'utf8').matchAll(STATIC_IMPORT)) {
      if (spec.startsWith('.') || spec.startsWith('@/')) {
        const next = resolveLocal(file, spec)
        if (next) queue.push({ file: next, path: [...path, next.slice(SRC.length + 1)] })
      } else if (!packages.has(spec)) {
        packages.set(spec, path)
      }
    }
  }
  return packages
}

describe('entry bundle', () => {
  it.each(LAZY_ONLY)('does not reach %s through a static import', (pkg) => {
    const packages = staticPackages()
    const hits = [...packages].filter(([spec]) => spec === pkg || spec.startsWith(`${pkg}/`))
    expect(hits.map(([spec, path]) => `${spec} via ${path.join(' → ')}`)).toEqual([])
  })

  it('walks the real graph (vue and the router are reached)', () => {
    const packages = staticPackages()
    expect(packages.has('vue')).toBe(true)
    expect(packages.has('vue-router')).toBe(true)
  })
})
