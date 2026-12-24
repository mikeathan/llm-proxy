// MapLibre and what it needs to run under this app's content policy: its worker is a file of this app, never a blob. It is about 1.5 MB, so this module
// is only ever imported by `import()`, when a map is about to be drawn.
import { Map, Marker, NavigationControl, ScaleControl, setWorkerUrl } from 'maplibre-gl'
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?url'
import 'maplibre-gl/dist/maplibre-gl.css'

setWorkerUrl(new URL(workerUrl, window.location.href).href)

export { Map, Marker, NavigationControl, ScaleControl }
