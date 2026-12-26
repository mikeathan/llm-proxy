import type { MapArea, MapLayer, MapLook, MapViewId, PlacesCentre, PositionProblem, TravelBy } from '../types/places'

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
export const PLACES_AREA = 'The map in sight'
export const PLACES_SAVED_TYPE = 'saved place'
/** What the name search calls a town, a street or a region: something to look around in, not a place with a panel of its own. */
export const PLACES_AREA_TYPES: readonly string[] = [
  'city', 'town', 'village', 'hamlet', 'suburb', 'quarter', 'neighbourhood', 'borough', 'district', 'municipality', 'locality', 'county', 'state', 'region', 'province', 'country',
  'administrative', 'postcode', 'residential', 'house', 'primary', 'secondary', 'tertiary', 'unclassified', 'living street', 'pedestrian', 'trunk', 'motorway',
]

export const PLACES_FROM_WORDS: Record<PlacesCentre['from'], string> = {
  here: 'Your browser’s location. The assistant can use it for 30 minutes, then it is forgotten.',
  start: 'Your saved start point.',
  place: 'A place you searched for.',
  pin: 'A pin you dropped.',
  result: 'A map the assistant showed.',
  area: 'The part of the map you moved to.',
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
export const PLACES_KINDS_LABEL = 'Quick searches'
export const KINDS_MORE = 'More'
export const KINDS_TITLE = 'All categories'
export const KINDS_FIND = 'Find or add a category'
export const KINDS_HINT = 'Tyres, Amazon locker, a brand…'
export const KINDS_OWN = 'Your own'
export const KINDS_NOTE = 'Press a name to search. Press + to keep it in the row.'
export const KINDS_RESET = 'Back to the first row'
export const KINDS_ADD = (label: string): string => `Add ${label} to the row`
export const KINDS_DROP = (label: string): string => `Take ${label} out of the row`
export const KINDS_SEARCH = (text: string): string => `Search for “${text}”`
export const KINDS_KEEP = (text: string): string => `Add “${text}” to the row`

export const FILTERS_LABEL = 'Filters'
export const FILTERS_TITLE = 'What the place must have'
export const FILTERS_CLEAR = 'Clear filters'
export const FILTERS_HOURS = 'Show opening hours in the list'
export const FILTERS_NOTE = 'Reads the OpenStreetMap entry of each place, so the first look takes a few seconds. A place whose entry says nothing is left out.'
export const PLACES_DISTANCE_LABEL = 'How far'

export const PLACES_OFF_TITLE = 'Around me is off'
export const PLACES_OFF_BODY = 'Switch it on to see a map and find what is near you. The map and what is known about places come from free public services; they see which area and places you look at.'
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
export const PLACES_SAVED_NONE = 'Open a place, or click the map to drop a pin, then save it. Saved places stay on the map, and the assistant knows them by name.'
export const PLACES_SAVED_SHORT = 'Saved'
export const PLACES_SAVED_FIND = 'Find a saved place'
export const PLACES_SAVED_FAVOURITES = 'Favourites'
export const PLACES_SAVED_REST = 'Other places'
export const PLACES_SAVED_AROUND = (name: string): string => `Look around ${name}`
export const PLACES_POINT_LABEL = 'Go to coordinates'
export const PLACES_POINT_HINT = '51.5007, -0.1246'
export const PLACES_POINT_GO = 'Go'
export const PLACES_POINT_WRONG = 'Type latitude and longitude, such as 51.5007, -0.1246.'
export const PLACES_START_TYPE = 'start point'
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

/** The same on a phone's one row, where the whole line is for a screen reader and the open list. */
export const placesFoundShort = (total: number): string => `${total} found`
/** The panel under a phone's map, which opens low. */
export const PANEL_MORE = 'Show more'
export const PANEL_LESS = 'Show less'

// The panel of one place.
export const PLACE_BACK = 'Back to the list'
export const PLACE_BACK_MAP = 'Back to the map'
export const PLACE_LOADING = 'Reading about this place'
export const PLACE_FAILED = 'What is known of it could not be read'
export const PLACE_WEBSITE = 'Website'
export const PLACE_MENU = 'Menu'
export const PLACE_ASK = 'Ask the assistant'
export const PLACE_AROUND = 'Look around here'
export const PLACE_HOURS = 'Opening hours'
export const PLACE_ADDRESS = 'Address'
export const PLACE_PHONE = 'Phone'
export const PLACE_ARTICLE = 'Read the article'
export const PLACE_FACTS = 'Good to know'
export const PLACE_BARE = 'Its OpenStreetMap entry says nothing more. The assistant can look for a website.'
export const PLACE_OPEN_NOTE = 'By the published hours. Public holidays can differ.'
export const PLACE_CHECKED = (day: string): string => `Entry last confirmed ${day}`
export const PLACE_PHOTO_CREDIT = (credit: string, license: string): string => [credit && `Photo: ${credit}`, license].filter(Boolean).join(', ') || 'Photo from Wikimedia Commons'
export const PLACE_EDIT = 'Edit'
export const PLACE_EDIT_DONE = 'Save changes'
export const PLACE_EDIT_CANCEL = 'Cancel'
export const PLACE_NAME = 'Name'
export const PLACE_NOTE = 'Note'
export const PLACE_GROUP = 'Group'
export const PLACE_GROUP_HINT = 'Food, Holiday 2027…'
export const PLACE_FAVOURITE = 'Favourite'
export const PLACE_UNSAVE = 'Remove from saved'
/** The question the assistant's message box is given; the owner reads it, changes it and sends it. */
export const placeQuestion = (name: string, type: string, address: string): string =>
  `Find out more about ${name}${type ? ` (${type}${address ? `, ${address}` : ''})` : ''}. Look at its own website and what is written about it, and tell me what is worth knowing before I go.`

// The way to a place: all of it is in the route view, which a place's Directions opens.
export const ROUTE_TITLE = 'Directions'
export const ROUTE_BACK = 'Back'
export const ROUTE_FROM = 'From'
export const ROUTE_TO = 'To'
export const ROUTE_SWAP = 'Swap start and destination'
export const ROUTE_CHANGE = (end: string, name: string): string => `${end} ${name}. Change it.`
export const ROUTE_END_HINT = 'town, address'
export const ROUTE_MY_LOCATION = 'My location'
export const ROUTE_PRESS_MAP = 'Or press a point on the map.'
export const ROUTE_MAP_POINT = 'Point on the map'
export const TRAVEL_LABEL = 'How to travel'
export const TRAVEL_WAYS: readonly { value: TravelBy; label: string }[] = [{ value: 'walk', label: 'Walk' }, { value: 'cycle', label: 'Cycle' }, { value: 'drive', label: 'Drive' }]
export const ROUTE_LOADING = 'Finding the way'
export const ROUTE_FAILED = 'No route to show'
export const ROUTE_FAILED_NEXT = 'Change an end or the way of travelling, or try again.'
export const ROUTE_ELSEWHERE = 'Try on OpenStreetMap'
/** There is no live traffic without an account, so a time is never shown without saying so. */
export const ROUTE_TIME_NOTE: Record<TravelBy, string> = {
  walk: 'At a steady pace. Closures are not known.', cycle: 'At a steady pace. Closures are not known.', drive: 'Without traffic, which is not known here. Allow more time when it is busy.',
}
export const ROUTE_STEPS_SHOW = (count: number): string => (count === 1 ? 'Show 1 step' : `Show ${count} steps`)
export const ROUTE_STEPS_HIDE = 'Hide the steps'
export const ROUTE_SENT = 'Routes come from the free OSRM service of FOSSGIS. It is sent both ends, to about 10 m, and keeps requests in its log.'

// The map itself.
export const MAP_VIEWS: readonly { value: MapViewId; label: string }[] = [
  { value: 'city', label: 'City' }, { value: 'transit', label: 'Transit' }, { value: 'terrain', label: 'Terrain' }, { value: 'satellite', label: 'Satellite' },
]
export const MAP_VIEWS_LABEL = 'Map view'
export const MAP_3D = '3D'
export const MAP_3D_LABEL = 'Hills and buildings in 3D. Drag with the right button, or with two fingers, to turn and tilt.'
export const MAP_SEARCH_AREA = 'Search this area'
export const MAP_LABEL = 'Map of the places found. The same places are in the list.'
export const MAP_NO_WEBGL = 'This browser cannot draw the map, because WebGL is off. The list still works.'
export const MAP_TROUBLE = 'Some of the map could not be loaded. The list still works.'
export const MAP_COARSE = 'No closer pictures here.'
export const MAP_GOOGLE = 'Open in Google Maps'
export const MAP_LOADING = 'Drawing the map'
/** The credit the map's makers ask for; it is always in sight. */
export const MAP_CREDITS: readonly { label: string; href: string }[] = [
  { label: 'OpenFreeMap', href: 'https://openfreemap.org' },
  { label: '© OpenMapTiles', href: 'https://www.openmaptiles.org/' },
  { label: 'Data from OpenStreetMap', href: 'https://www.openstreetmap.org/copyright' },
]
const ROUTE_CREDIT = { label: 'Route: FOSSGIS OSRM', href: 'https://routing.openstreetmap.de/about.html' } as const
/** The route service asks for this link beside its routes. */
export const MAP_FIX = { label: 'Report a mistake in the map', href: 'https://www.openstreetmap.org/fixthemap' } as const
const HILLS_CREDIT = { label: '© Mapterhorn', href: 'https://mapterhorn.com/attribution' } as const
export const mapCredits = (look: MapLook, route = false): readonly { label: string; href: string }[] =>
  [...MAP_CREDITS, ...(look.threeD || look.view === 'terrain' || look.view === 'satellite' ? [HILLS_CREDIT] : []), ...(route ? [ROUTE_CREDIT] : [])]

// The stack page.
export const START_TITLE = 'Start point'
export const START_INFO = 'Where a look around begins when your browser gives no location. The assistant uses it too; it is told names and distances, never the coordinates.'
export const START_NONE = 'No start point yet. Search for your town, a station or a landmark near you.'
export const START_CHANGE = 'Change'
export const START_CLEAR = 'Remove'

export const STORAGE_TITLE = 'Map on this computer'
export const STORAGE_INFO = 'What you look at is kept here, so it opens at once the next time and works without the internet. The oldest goes first when the limit is reached. Backups leave it out, because all of it can be fetched again.'
export const STORAGE_CACHE = 'Looked at lately'
export const STORAGE_LIMIT = 'Limit'
export const STORAGE_LIMITS: readonly number[] = [100, 250, 500, 1000, 2000, 5000]
export const STORAGE_CLEAR = 'Clear'
export const STORAGE_CLEARED = 'The kept map is cleared. Saved areas stay.'
export const AREAS_TITLE = 'Saved areas'
export const AREAS_NONE = 'Save an area to have its map without the internet, for a trip or a slow connection.'
export const AREAS_ADD = 'Save an area'
export const AREA_WHERE = 'Middle of the area'
export const AREA_SIZE = 'Reaches'
export const AREA_SIZES: readonly number[] = [2000, 5000, 10_000, 25_000]
export const AREA_LAYERS_LABEL = 'What to keep'
export const AREA_LAYERS: readonly { value: MapLayer; label: string }[] = [
  { value: 'streets', label: 'Streets and places' }, { value: 'terrain', label: 'Hills' }, { value: 'satellite', label: 'Satellite' },
]
export const AREA_SAVE = 'Download'
export const AREA_GUESS = (size: string): string => `At most about ${size}, less outside a city`
export const AREA_LIMIT_NOTE = 'One download takes at most 50 MB for each kind of map, as the free map service asks. A big city is then kept in full only around its middle.'
export const AREA_UPDATE = 'Update'
export const AREA_REMOVE = (name: string): string => `Remove ${name}`
export const AREA_REMOVE_ASK = (name: string, size: string) => ({ title: `Remove ${name}?`, message: `Its map (${size}) is deleted from this computer. You can download it again.`, type: 'warning', confirmText: 'Remove' } as const)
export const AREA_STATES: Readonly<Record<MapArea['state'], string>> = { waiting: 'Waiting', loading: 'Downloading', kept: 'Kept', stopped: 'Stopped' }

export const PRIVACY_TITLE = 'What leaves this computer'
export const PRIVACY_LINES: readonly { who: string; sees: string }[] = [
  { who: 'OpenFreeMap', sees: 'Which part of the map is shown or searched. It draws the map and knows what is on it. The same for the city of an experiment in the Lab.' },
  { who: 'Photon', sees: 'The names you search for and some categories, with a position rounded to about 100 m so that near results come first. Also the city an opened experiment in the Lab is set in, without a position.' },
  { who: 'Mapterhorn', sees: 'Which part of the map is shown in the Terrain and Satellite views and in 3D.' },
  { who: 'Google', sees: 'Nothing, unless you press Open in Google Maps in the Satellite view. That opens the spot you are looking at in a new tab.' },
  { who: 'Nominatim (OpenStreetMap)', sees: 'Which places you open, and which places a filter checks. It is free, with a limit of one request a second, which this service keeps.' },
  { who: 'FOSSGIS (routes)', sees: 'Only when you press Directions on a place: where the route starts and ends, to about 10 m, and how you travel. It keeps requests in its log. A route is not kept here.' },
  { who: 'Wikipedia and Wikimedia', sees: 'Which well-known places you open. This service fetches the text and the picture, not your browser.' },
  { who: 'Your model', sees: 'The names of places near you and how far they are, never coordinates. A cloud model’s provider sees those names, and they say roughly where you are.' },
]

// The chat card.
export const PLACES_CARD_LABEL = 'Map of places'
export const PLACES_CARD_SHOW = 'Show the map'
export const PLACES_CARD_OPEN = 'Open on the dashboard'
export const PLACES_CARD_DISMISS = 'Hide'
export const PLACES_CARD_GONE = 'This map is no longer kept. Ask again to see it.'
