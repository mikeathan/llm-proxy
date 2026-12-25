let text: Promise<string> | undefined

/** The library an experiment's frame is handed (ADR-0188): from this page's own files only, read once, when the first experiment is opened. */
export function loadFrameLibrary(): Promise<string> {
  text ??= import('virtual:frame-library').then((m) => m.default)
  text.catch(() => { text = undefined })
  return text
}
