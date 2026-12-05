// Words of the Weather dashboard card. The conditions are the Newsroom's (WEATHER_CONDITIONS): one vocabulary for every place weather is drawn.
export const WEATHER_CARD_LABEL = 'Weather'
export const WEATHER_CARD_READING = 'Reading the weather'
export const WEATHER_CARD_SET_UP = 'Set up weather'
export const WEATHER_CARD_CHECK = 'Check the weather service'
export const WEATHER_CARD_RETRY = 'Try again'
export const WEATHER_CARD_OFFLINE = 'The weather could not be asked for.'
export const weatherCardOld = (minutes: number): string => `Last forecast, ${minutes} minutes old`
