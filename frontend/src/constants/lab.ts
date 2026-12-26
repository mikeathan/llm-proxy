import type { LabExample } from '../types/lab'
import type { ScriptBuildStage } from '../types/agentHousekeeping'
import type { ChatListWords } from '../types/assistant'

export const LAB_BOARD = 'lab-view'
export const LAB_BOARD_NAME = 'Lab'

export const LAB_POLL_MS = 2000
/** The most of a request; the server holds the same number (core/scriptbuild, MaxExperimentRunes). */
export const LAB_REQUEST_MAX = 2000
/** How many versions one experiment keeps (core/lab, MaxVersions). */
export const LAB_VERSIONS_KEPT = 30

export const LAB_TITLE = 'What do you want to try?'
export const LAB_CAN = 'Describe something to see, simulate or play with. The model writes one page that runs here, in 3D or flat, or code with a small editor and terminal. Say how it should look (low poly, realistic, textures, shadows, real physics) and it is followed; say nothing and it aims for high quality. Then say what to change, as often as you like.'
export const LAB_CANNOT = 'It runs in your browser with no internet and none of your data. Code runs as JavaScript: it cannot run Python or use your files.'
export const LAB_REQUEST_LABEL = 'Your experiment'
export const LAB_REQUEST_HINT = 'Name what moves, the rules it follows and the controls you want.'
export const LAB_MODEL = 'Model'
export const LAB_MAKE = 'Make it'
export const LAB_STARTING = 'Starting…'
export const LAB_EXAMPLES = 'Or start from an example'
export const LAB_NEW = 'New experiment'
export const LAB_ALL = 'All experiments'
export const LAB_AGAIN = 'Start again'
export const LAB_PLAY = 'Play'
export const LAB_PAUSE = 'Pause'
export const LAB_LOADING = 'Loading the experiment'
export const LAB_PLAYER = 'Player'
export const LAB_TIMELINE = 'Timeline'
export const LAB_SPEED_LABEL = 'Speed'
/** The speeds of the player, as the control holds them. */
export const LAB_SPEEDS = ['0.25', '0.5', '1', '2', '4'].map((value) => ({ value, label: `${value}×` }))
/** How many seconds the timeline shows: the first that holds what has been played, so that it grows with a simulation that never ends. */
export const LAB_SPANS = [30, 60, 120, 300, 600, 1800, 3600] as const
/** The marks under the timeline, as shares of it. Every span above divides by three into whole seconds. */
export const LAB_MARKS = [0, 1 / 3, 2 / 3, 1] as const
export const labPlace = (at: string, of: string) => `${at} of ${of}`
export const LAB_CHANGE_LABEL = 'What to change'
export const LAB_CHANGE = 'Change it'
export const LAB_FIX = 'Fix it'
export const LAB_FIX_NOTE = 'It stopped with an error. Fix it tells the model the kind of error and the line, nothing else.'
export const LAB_RETRY = 'Try again'
export const LAB_STOP = 'Stop the build'
export const LAB_HISTORY = 'Requests'
export const LAB_FIXED = 'Fix the error it stopped with'
export const LAB_NOT_STARTED = 'The experiment was not started.'
export const LAB_NOT_READ = 'The experiments could not be read.'
export const LAB_NOT_SAVED = 'That was not saved.'
export const LAB_BUILDING = 'Building'
/** What a running build is doing. The words are the Lab's own: its page is read by a check and never run on the server, unlike a script (BUILD_STAGES). */
export const LAB_STAGES: Record<ScriptBuildStage, string> = {
  waiting: 'Queued, model busy',
  asking: 'Prompt sent, awaiting output',
  loading: 'Loading model into memory',
  thinking: 'Reasoning',
  writing: 'Generating code',
  testing: 'Static check',
  fixing: 'Check failed, regenerating',
  again: 'Unusable response, retrying',
}
/** The most is the server's (core/scriptbuild, TotalTimeout). */
export const LAB_BUILD_LENGTH = 'Usually 5 to 10 min, 25 min at most. It runs on the server, so you can leave this page.'
/** How much the model has written in this stage. The server counts characters, not tokens. */
export const labWritten = (count: string) => `${count} chars`
export const labRate = (rate: string) => `${rate} chars/s`
export const LAB_SPEED = 'Output rate'
export const LAB_SPEED_UNIT = 'characters per second'
export const LAB_LOG = 'Build log'
export const LAB_LOG_TEXT = 'Steps and code'
export const LAB_LOG_SHOW = 'Show the build log'
export const LAB_LOG_HIDE = 'Hide the build log'
export const LAB_FOLLOW = 'Follow'
export const labAttempt = (n: number) => `attempt ${n}`
export const labQuiet = (since: string) => `No output from the model for ${since}. The request may have stalled: stop it and try again.`

export const LAB_LIST_WORDS: ChatListWords = {
  heading: 'Experiments',
  search: 'Search experiments',
  clear: 'Delete all experiments…',
  empty: 'No experiments yet. They are kept here until you delete them.',
  noMatch: 'No experiment matches',
  untitled: 'Untitled experiment',
  title: 'Experiment title',
  running: LAB_BUILDING,
  stop: LAB_STOP,
}

export const labDeleteQuestion = (title: string) => ({
  title: `Delete “${title}”?`, message: 'The experiment goes with all its requests and versions. A build that is running is stopped. This cannot be undone.', type: 'warning' as const, confirmText: 'Delete',
})
export const labDeleteAllQuestion = (n: number) => ({
  title: 'Delete every experiment?', message: `All ${n} experiments go with their requests and versions, and a build that is running is stopped. This cannot be undone.`, type: 'warning' as const, confirmText: 'Delete all',
})

export const LAB_EXAMPLE_LIST: readonly LabExample[] = [
  { kind: '3D', title: 'Solar system', request: 'A 3D solar system: the sun and the eight planets on flat orbits, each in its own colour and moving at its real speed compared with the others. Distances and sizes are made smaller so that all fit; say so. A checkbox that shows the orbits.' },
  { kind: '3D', title: 'Molecules', request: 'A 3D ball-and-stick model of a molecule. A dropdown chooses water, methane, ammonia or benzene, with the right angles between the bonds. Colour the atoms by element and show which colour is which.' },
  { kind: '3D', title: 'Surface of a formula', request: 'A 3D surface of z = sin(a·x)·cos(b·y) over x and y from -5 to 5, coloured by height. Sliders for a and b change it at once.' },
  { kind: 'Simulation', title: 'Bouncing balls', request: '30 balls of different sizes fall into a 3D glass box, bounce off the walls, the floor and each other, and lose a little energy each time. Sliders for gravity and bounciness, and a button for Drop again.' },
  { kind: 'Simulation', title: 'Double pendulum', request: 'A double pendulum on a 2D canvas, simulated with its real equations. The end draws a trail that fades. Sliders for the two lengths and the two masses. A second pendulum in another colour starts a hundredth of a degree away, to show chaos.' },
  { kind: 'Simulation', title: 'Spread of an illness', request: '200 dots move about on a 2D canvas. One is ill at the start; an ill dot can infect one it touches and recovers after a while. Below, a chart draws how many are healthy, ill and recovered as time goes on. Sliders for the chance to infect and the time to recover.' },
  { kind: 'Explore', title: 'Waves that meet', request: 'Two sources in water seen from above on a 2D canvas, sending round waves that add up and cancel out. Sliders for the distance between the sources and the wavelength. The sources can be dragged.' },
  { kind: 'Simulation', title: 'Tsunami', request: 'A tsunami that hits an island, with real water physics: it slows and grows as it nears the shore, breaks, floods the land and drains back. Trees and houses on the island, spray and foam, a stormy sky. A slider for the height of the wave and a button that sends one.' },
  { kind: 'Code', title: 'Prime numbers', request: 'Code that finds the prime numbers up to a limit with a sieve, and prints how many there are, the last ten and the time it took. In an editor, so that I can change it and run it again.' },
  { kind: 'Explore', title: 'Sorting, side by side', request: 'Bubble sort, insertion sort, merge sort and quicksort run side by side on the same shuffled bars, one step at a time, with the number of comparisons under each. A Shuffle again button.' },
]
