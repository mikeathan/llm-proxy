// Words and bounds of a source's sign-in steps (ADR-0149). The server holds the same bounds (sources.MaxSteps and friends) and checks them for real.

export const SIGN_IN_MAX_STEPS = 4
export const SIGN_IN_MAX_PAIRS = 8
export const SIGN_IN_MAX_RESULTS = 4

export const SIGN_IN_ACCOUNT = 'Your account'
export const SIGN_IN_ACCOUNT_HINT = 'Typed here and sealed on this computer. They never come back to the screen.'
export const SIGN_IN_KEEP = 'Leave every box empty to keep the stored ones; to change one, type them all.'
export const SIGN_IN_RETYPE = 'The steps now send a secret somewhere new, so type them all again.'
export const signInSentTo = (hosts: readonly string[]): string => (hosts.length ? `Sent only to ${hosts.join(', ')}` : 'Not sent by any step yet')
/** A secret's or a value's name as a label: app_key reads "App key". */
export const signInSecretLabel = (name: string): string => {
  const words = name.replace(/_+/g, ' ').trim()
  return words ? words[0]!.toUpperCase() + words.slice(1) : name
}
export const SIGN_IN_SHOW = 'Show'
export const SIGN_IN_HIDE = 'Hide'
export const signInShowLabel = (name: string, shown: boolean): string => `${shown ? 'Hide' : 'Show'} ${name}`

export const SIGN_IN_HOW = 'How it signs in'
export const signInHowSummary = (steps: number, hosts: readonly string[]): string =>
  `${steps} ${steps === 1 ? 'step' : 'steps'}${hosts.length ? ` · ${hosts.join(', ')}` : ''}`
export const SIGN_IN_HOW_HINT = 'Each step is one request, run in order. A step can use what an earlier one kept: {step:name}. Secrets go in as {secret:name}, plain values as {value:name}.'
export const SIGN_IN_SECRETS = 'Secret names'
export const SIGN_IN_SECRETS_HINT = 'The names of the boxes above, such as email and password. Their values are never part of the steps.'
export const SIGN_IN_VALUES = 'Plain values'
export const SIGN_IN_VALUES_HINT = 'Values that are no secret, such as an app key or a region.'
export const SIGN_IN_SEND = 'Every read sends'
export const SIGN_IN_SEND_HINT = 'The headers each read carries once signed in, such as Authorization: Bearer {step:access_token}.'
export const SIGN_IN_LIMITED = 'Statuses that mean slow down'
export const SIGN_IN_LIMITED_HINT = 'Besides 429. The source is not asked again until its least time between reads has passed.'

export const SIGN_IN_ADD_STEP = 'Add step'
export const SIGN_IN_STEPS_FULL = `A sign-in has at most ${SIGN_IN_MAX_STEPS} steps.`
export const SIGN_IN_REMOVE_STEP = 'Remove'
export const signInMoveLabel = (name: string, up: boolean): string => `Move ${name} ${up ? 'up' : 'down'}`
export const signInRemoveLabel = (name: string): string => `Remove the step ${name}`
export const SIGN_IN_STEP_NAME = 'Name'
export const SIGN_IN_METHOD = 'Method'
export const SIGN_IN_URL = 'Address'
export const SIGN_IN_BODY = 'Sends its fields as'
export const SIGN_IN_BODY_OPTIONS = [
  { value: '', label: 'No body' },
  { value: 'form', label: 'Form' },
  { value: 'json', label: 'JSON' },
] as const
export const SIGN_IN_FIELDS = 'Fields'
export const SIGN_IN_HEADERS = 'Headers'
export const SIGN_IN_RESULTS = 'Keeps'
export const SIGN_IN_RESULTS_HINT = 'A name, and where it is: a path in the answer (sessionInfo.sessionToken), a header, or a claim of an earlier result (access_token.username). Plain marks one that is no secret, which a read may use as {auth:name}.'
export const SIGN_IN_ERRORS = 'When it answers'
export const SIGN_IN_ERRORS_HINT = 'Your own words for an answer you know, such as errorCode 206001: finish setting up the account in the app.'
export const SIGN_IN_FROM_OPTIONS = [
  { value: '', label: 'Body' },
  { value: 'header', label: 'Header' },
  { value: 'claim', label: 'Claim' },
] as const
export const SIGN_IN_PLAIN = 'Plain'
export const SIGN_IN_ADD_ROW = 'Add'
export const signInAddRowLabel = (what: string): string => `Add to ${what.toLowerCase()}`
export const signInRemoveRowLabel = (what: string, i: number): string => `Remove row ${i + 1} of ${what.toLowerCase()}`
export const SIGN_IN_PAIR_NAME = 'Name'
export const SIGN_IN_PAIR_VALUE = 'Value'
export const SIGN_IN_RESULT_PATH = 'Where'
export const SIGN_IN_ERROR_PATH = 'Path'
export const SIGN_IN_ERROR_EQUALS = 'Equals'
export const SIGN_IN_ERROR_SAYS = 'Says'

export const SIGN_IN_TEST_TITLE = 'Sign-in'
export const signInFound = (names: readonly string[]): string => `Kept ${names.join(', ')}`
export const SIGN_IN_STEP_OK = 'Worked'
export const SIGN_IN_STEP_FAILED = 'Failed'
export const SIGN_IN_STEP_SKIPPED = 'Not run'
