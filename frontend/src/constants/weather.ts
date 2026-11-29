// Settings · Weather: the words of the screen. The service list, each one's region and whether it needs a key come from the server (config.weather_providers).

export const WEATHER_TITLE = 'Weather'
export const WEATHER_INFO =
  'One place and one forecast service for the whole app: the Newsroom brief reads it, and so can anything else that shows weather. The forecast is fetched at most every 30 minutes, and if a refresh fails the last good forecast is kept and marked old.'
export const WEATHER_SAVE_LABEL = 'Save weather settings'

export const WEATHER_SERVICE_LABEL = 'Forecast service'
export const WEATHER_NO_SERVICE = 'Choose a service'
export const WEATHER_KEY_LABEL = 'Key'
export const WEATHER_KEY_HINT = 'Stored encrypted. A key stays on this computer and goes only to the service it belongs to.'
export const weatherKeyHelp = (help: string): string => 'Get one: ' + help + '.'

export const WEATHER_PLACE_LABEL = 'Place'
export const WEATHER_PLACE_NONE = 'No place chosen'
export const WEATHER_PLACE_SEARCH_LABEL = 'Find a town or postcode'
export const WEATHER_PLACE_SEARCH_BUTTON = 'Search'
export const WEATHER_PLACE_CHANGE = 'Change place'
export const WEATHER_PLACE_NO_MATCH = 'Nothing matched. Try a nearby town, or add the country.'
// Where what the owner types goes, said once beside the field: it is a different recipient from the forecast service.
export const WEATHER_PRIVACY =
  "What you type to find a place goes to Open-Meteo's place search, whichever service you choose. The forecast request sends only the place's coordinates, rounded to about 10 km, never its name."

export const WEATHER_STATE_LINES = {
  not_set_up: 'Not set up. Choose a service and a place.',
  no_key: 'This service needs a key before it can be asked.',
  ready: 'Set up.',
} as const

export const WEATHER_TEST_BUTTON = 'Test'
export const WEATHER_TEST_SAVE_FIRST = 'Save your changes first: the test reads what is saved.'
export const WEATHER_TEST_RUNNING = 'Reading the forecast'
export const WEATHER_TEST_FAILED = 'The test could not be run.'
export const WEATHER_TEST_OLD = 'This is the last good forecast; the latest refresh failed.'
export const weatherTestWhere = (place: string, hours: number): string => 'The next ' + hours + ' hours for ' + place

/** What to do about each kind of problem the test can report. */
export const WEATHER_PROBLEM_FIX = {
  not_set_up: 'Choose a place and a service, save, then test.',
  no_key: 'Paste the key, save, then test.',
  key_refused: 'Check the key was copied whole, that the service has it switched on, and that it is not over its quota. Replace it and save.',
  unavailable: 'The service did not answer. Check the computer is online and that the network guardrails allow internet access, then test again.',
} as const

export const WEATHER_CONDITION_WORDS: Record<string, string> = {
  clear: 'Clear', partly_cloudy: 'Partly cloudy', cloudy: 'Cloudy', fog: 'Fog', drizzle: 'Drizzle', rain: 'Rain', showers: 'Showers', snow: 'Snow',
  thunderstorm: 'Thunderstorm', unknown: 'No reading',
}
export const weatherConditionWord = (c: string): string => WEATHER_CONDITION_WORDS[c] ?? WEATHER_CONDITION_WORDS.unknown!

export const weatherRemoveKeyTitle = (service: string): string => 'Remove the ' + service + ' key?'
export const WEATHER_REMOVE_KEY_MESSAGE = 'The stored key is deleted now. Weather from this service stops until a key is saved again.'
