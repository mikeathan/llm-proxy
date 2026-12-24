import type { PlacesCentre, PositionProblem } from '../types/places'

export const PLACES_BOARD = 'places'
export const PLACES_TITLE = 'Places'
export const PLACES_BOARD_NAME = 'Around me'
export const PLACES_SETUP_LABEL = 'Setup'
export const PLACES_TAB_LABELS = { modules: 'Modules' } as const

/** The first kind a look around uses, before the owner picks another. */
export const PLACES_FIRST_KIND = 'interesting'
export const PLACES_FIRST_METERS = 1500
export const PLACES_DISTANCES: readonly number[] = [500, 1500, 3000, 5000]

export const PLACES_HERE = 'Your location'
export const PLACES_START = 'Your start point'
export const PLACES_PIN = 'Dropped pin'

export const PLACES_FROM_WORDS: Record<PlacesCentre['from'], string> = {
  here: 'Your browser’s location. The assistant can use it for 30 minutes, then it is forgotten.',
  start: 'Your saved start point.',
  place: 'A place you searched for.',
  pin: 'A pin you dropped.',
  result: 'A map the assistant showed.',
}

export const POSITION_PROBLEMS: Record<PositionProblem, { title: string; body: string }> = {
  insecure: {
    title: 'This address cannot read your location',
    body: 'Browsers share a location only with pages on HTTPS or localhost, and this page is on plain HTTP. Search for a town, or click the map, and save it as your start point. To use your location, set up HTTPS.',
  },
  unsupported: { title: 'This browser has no location', body: 'Search for a town, or click the map, and save it as your start point.' },
  denied: { title: 'Your browser blocked the location', body: 'Allow it in the site settings beside the address bar and press Use my location again, or search for a town.' },
  unavailable: { title: 'Your device could not find its location', body: 'Check that location is on for this device, or search for a town.' },
  timeout: { title: 'Finding your location took too long', body: 'Press Use my location again, or search for a town.' },
}
export const PLACES_HTTPS_LINK = 'How to set up HTTPS'

export const PLACES_USE_LOCATION = 'Use my location'
export const PLACES_FORGET_LOCATION = 'Forget my location'
export const PLACES_WHERE_LABEL = 'Look around a town or landmark'
export const PLACES_WHERE_HINT = 'Town or landmark'
export const PLACES_WHERE_NONE = 'No place with that name was found. Add the country, or try another spelling.'
export const PLACES_WHAT_LABEL = 'What to look for'
export const PLACES_WHAT_HINT = 'Bookshop, playground, a name…'
export const PLACES_KINDS_LABEL = 'Kinds of place'
export const PLACES_DISTANCE_LABEL = 'How far'

export const PLACES_OFF_TITLE = 'Around me is off'
export const PLACES_OFF_BODY = 'Switch it on to see a map and find what is near you. The map comes from OpenFreeMap and the place search from Photon; they see which area you look at.'
export const PLACES_OFF_LINK = 'Open the Modules tab'
export const PLACES_NOWHERE_TITLE = 'Where should I look?'
export const PLACES_NOWHERE_BODY = 'Use your location, search for a town, or click the map.'
export const PLACES_NOTHING_TITLE = 'Nothing found here'
export const PLACES_NOTHING_BODY = 'Look further, or pick another kind of place.'
export const PLACES_LOADING = 'Looking around'
export const PLACES_FAILED = 'The search did not finish'
export const PLACES_FAILED_NEXT = 'Check the internet connection, then try again.'
export const PLACES_RETRY = 'Try again'
export const PLACES_LIST_LABEL = 'Places found'

export const PLACES_LOOK_HERE = 'Look around here'
export const PLACES_MAKE_START = 'Make it my start point'
export const PLACES_SAVE = 'Save place'
export const PLACES_REMOVE_PIN = 'Remove pin'
export const PLACES_PIN_MIDDLE = 'Pin the middle of the map'
export const PLACES_PIN_NAME_LABEL = 'Name of the place'
export const PLACES_SAVED_TITLE = 'Saved places'
export const PLACES_SAVED_NONE = 'Click the map to drop a pin, then save it. Saved places stay on the map, and the assistant knows them by name.'
export const PLACES_OSM_LINK = 'OpenStreetMap page'
export const PLACES_REMOVE_SAVED = (name: string): string => `Remove ${name}`
export const PLACES_REMOVED = (name: string): string => `Removed ${name}`
export const PLACES_SAVED = (name: string): string => `Saved ${name}`
export const PLACES_START_SAVED = (name: string): string => `Your start point is now ${name}`
export const PLACES_START_REMOVED = 'Start point removed'

export const placesFoundLine = (what: string, total: number, shown: number, distance: string): string => {
  const count = total > shown ? `${total} found, the first ${shown} shown` : `${total} found`
  return `${what}: ${count} within ${distance}`
}

// The map itself.
export const MAP_LABEL = 'Map of the places found. The same places are in the list.'
export const MAP_NO_WEBGL = 'This browser cannot draw the map, because WebGL is off. The list still works.'
export const MAP_TROUBLE = 'Some of the map could not be loaded. The list still works.'
export const MAP_LOADING = 'Drawing the map'
/** The credit the map's makers ask for; it is always in sight. */
export const MAP_CREDITS: readonly { label: string; href: string }[] = [
  { label: 'OpenFreeMap', href: 'https://openfreemap.org' },
  { label: '© OpenMapTiles', href: 'https://www.openmaptiles.org/' },
  { label: 'Data from OpenStreetMap', href: 'https://www.openstreetmap.org/copyright' },
]

// The stack page.
export const START_TITLE = 'Start point'
export const START_INFO = 'Where a look around begins when your browser gives no location. The assistant uses it too; it is told names and distances, never the coordinates.'
export const START_NONE = 'No start point yet. Search for your town, a station or a landmark near you.'
export const START_CHANGE = 'Change'
export const START_CLEAR = 'Remove'
export const PRIVACY_TITLE = 'What leaves this computer'
export const PRIVACY_LINES: readonly { who: string; sees: string }[] = [
  { who: 'OpenFreeMap', sees: 'Which part of the map is shown or searched. It draws the map and knows what is on it.' },
  { who: 'Photon', sees: 'The names you search for, and a position rounded to about 100 m so that near results come first.' },
  { who: 'Your model', sees: 'The names of places near you and how far they are, never coordinates. A cloud model’s provider sees those names, and they say roughly where you are.' },
]

// The chat card.
export const PLACES_CARD_LABEL = 'Map of places'
export const PLACES_CARD_SHOW = 'Show the map'
export const PLACES_CARD_OPEN = 'Open on the dashboard'
export const PLACES_CARD_DISMISS = 'Hide'
export const PLACES_CARD_GONE = 'This map is no longer kept. Ask again to see it.'
