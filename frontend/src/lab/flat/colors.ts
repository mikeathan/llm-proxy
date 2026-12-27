// The colours of the flat stage by name. Those of the page follow its theme; the eight for things that are told apart by colour are in an order in which any two
// neighbours are told apart by colour-blind eyes too, in steps for a dark and for a light ground (checked against both grounds of the frame, 2026-12-27).

const SERIES = {
  dark: ['#338ced', '#e76624', '#00a888', '#d28e05', '#e24d8b', '#0aac23', '#9887ef', '#eb6263'],
  light: ['#257de0', '#f47230', '#00b894', '#f2a600', '#ee7fac', '#008a17', '#6a4ce2', '#ec4647'],
} as const
const NAMES = ['blue', 'orange', 'aqua', 'yellow', 'pink', 'green', 'violet', 'red'] as const
const OF_PAGE = ['bg', 'panel', 'text', 'muted', 'line', 'accent', 'on-accent', 'good', 'bad'] as const

export function colorsOf(root: Element = document.documentElement) {
  let known = new Map<string, string>()
  const isLight = () => (root as HTMLElement).style?.colorScheme === 'light'
  const read = (name: string): string => {
    if ((OF_PAGE as readonly string[]).includes(name)) return getComputedStyle(root).getPropertyValue(`--${name}`).trim() || (name === 'muted' ? '#9a948a' : '#e8e3d8')
    // Models write a colour of the page as they do in CSS.
    const inside = /^var\(\s*--([\w-]+)/.exec(name)
    if (inside) return read(inside[1]!)
    const n = /^[1-8]$/.test(name) ? Number(name) - 1 : (NAMES as readonly string[]).indexOf(name)
    return n >= 0 ? SERIES[isLight() ? 'light' : 'dark'][n]! : name
  }
  return {
    of(name: string): string {
      let color = known.get(name)
      if (color === undefined) known.set(name, (color = read(name)))
      return color
    },
    /** The next of the eight, by its place. */
    nth: (i: number) => SERIES[isLight() ? 'light' : 'dark'][i % SERIES.dark.length]!,
    /** The page may have another theme now. */
    forget() { known = new Map() },
  }
}
