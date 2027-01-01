import type { LabExample, LabPurpose } from '../types/lab'
import type { ScriptBuildStage } from '../types/agentHousekeeping'
import type { ChatListWords } from '../types/assistant'

export const LAB_BOARD = 'lab-view'
export const LAB_BOARD_NAME = 'Lab'

/** How tall the frame of an experiment may be: an explanation shows several stages under each other. The builder is told the same (core/widgetsource, purpose.go). */
export const LAB_MAX_HEIGHT = 1600
/** How long an experiment may take to show itself, longer than a widget: a scene is built in one go before its first picture, and a phone, or a browser that
 * runs scripts without its optimiser, is many times slower at that than a computer. */
export const LAB_START_MS = 30_000
export const LAB_POLL_MS = 2000
/** The most of a request; the server holds the same number (core/scriptbuild, MaxExperimentRunes). */
export const LAB_REQUEST_MAX = 2000
/** How many versions one experiment keeps (core/lab, MaxVersions). */
export const LAB_VERSIONS_KEPT = 30

export const LAB_TITLE = 'What do you want to try?'
export const LAB_CAN = 'Describe something to see, simulate or play with. The model writes one page that runs here, in 3D or flat, with inputs to try things, or code with a small editor, a terminal and a picture to draw on. Then say what to change, as often as you like.'
export const LAB_CANNOT = 'It runs in your browser with no internet and none of your data. Code runs as JavaScript: it cannot run Python or use your files.'
export const LAB_REQUEST_LABEL = 'Your experiment'
export const LAB_REQUEST_HINT = 'Name what moves, the rules it follows and the controls you want.'
export const LAB_MODEL = 'Model'
export const LAB_PURPOSE = 'Category'
/** The category of the list's filter that leaves nothing out. */
export const LAB_ANY = 'all'
export const LAB_FILTER = 'Show a category'
export const LAB_NONE_IN = 'None in this category.'
export const LAB_PURPOSE_NOTE = 'Used by the next change.'
const LAB_PURPOSE_LABELS: Record<Exclude<LabPurpose, ''>, string> = { scene: 'Scene', explain: 'Explain', code: 'Code' }
const LAB_PURPOSE_CHOICES = Object.entries(LAB_PURPOSE_LABELS).map(([value, label]) => ({ value, label }))
export const LAB_PURPOSES = [{ value: '', label: 'Auto' }, ...LAB_PURPOSE_CHOICES]
export const LAB_FILTERS = [{ value: LAB_ANY, label: 'All' }, ...LAB_PURPOSE_CHOICES]
export const labPurposeName = (purpose: Exclude<LabPurpose, ''>) => LAB_PURPOSE_LABELS[purpose]
export const LAB_PURPOSE_HELP: Record<LabPurpose, string> = {
  '': 'The model reads your request and picks a scene, an explanation or code.',
  scene: 'Something to look at, in rich 3D. Say how it should look, or it aims for high quality.',
  explain: 'Something to understand: a clear picture, mostly flat, with inputs that change it at once.',
  code: 'A program to read, change and run, in an editor. Text goes to a terminal, and what is to be seen, such as a fractal or a plot, is drawn beside it with sliders for its values.',
}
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

/** The bounds of what an experiment may say of its inputs and its picture (domain/labMessages.ts). */
export const LAB_INPUTS_MAX = 24
export const LAB_OPTIONS_MAX = 12
/** The paragraphs of an experiment's description that the page shows, and the most characters of each. */
export const LAB_NOTES_MAX = 6
export const LAB_NOTE_MAX = 1500
/** The most lines of what a page writes under its picture that the page shows. */
export const LAB_FIGURES_MAX = 40
/** From this width on, the inputs lie over the picture and it takes the window's height (LabInputs.vue); the same width as Tailwind's `lg`. */
export const LAB_WIDE_FROM = 1024
/** The height of the player under a picture, set aside before there is one, so that the picture does not give it up in front of the owner. */
export const LAB_PLAYER_ROOM = 62
/** A picture is shown this long after its experiment first speaks, when it has its size; and at the latest after the second, whatever it says. */
export const LAB_REVEAL_MS = 300
export const LAB_REVEAL_MOST_MS = 8000
/** Under this width a window is a phone's, whose height changes by itself. */
export const LAB_PHONE_BELOW = 640
/** What stands over and between the picture, its inputs and its player: the top bar, the experiment's name and its status line. */
export const LAB_AROUND_PICTURE = 130
export const LAB_INPUT_WORDS_MAX = 60
export const LAB_UNIT_MAX = 12
/** Characters of a data: address: some 9 MB of picture, which a whole screen of a sharp display stays under. */
export const LAB_PICTURE_MAX = 12_000_000
/** How long an experiment may take to hand over its picture, and how long it is left alone before the one for the list is taken. */
export const LAB_PICTURE_MS = 6000
export const LAB_PICTURE_AFTER_MS = 1500
/** The three uses of a picture: the longest side in pixels (0: as it is). The server takes no larger one (core/lab, picture.go). */
export const LAB_PICTURE_SIZES = {
  list: { side: 320, type: 'image/jpeg', quality: 0.8 },
  model: { side: 1024, type: 'image/jpeg', quality: 0.75 },
  file: { side: 0, type: 'image/png', quality: undefined },
} as const
export const LAB_SAVE_PICTURE = 'Save picture'
export const LAB_NO_PICTURE = 'This experiment has no picture to take: it draws on no canvas, or nothing is drawn yet.'
export const LAB_SEND_PICTURE = 'Show the model the picture'
export const LAB_SEND_PICTURE_NOTE = 'Sends what you see now along with this one change, to the model that writes the page. It needs a model that reads pictures.'
export const LAB_SEEN = 'with its picture'
export const LAB_COMPARE = 'Compare'
export const LAB_COMPARE_END = 'Stop comparing'
export const labVersionName = (n: number) => `Version ${n}`
export const labPictureFile = (title: string, n: number) => `${title.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '-').replace(/^-|-$/g, '').slice(0, 60) || 'experiment'}-v${n}.png`
export const LAB_LIST_HIDE = 'Hide the list'
export const LAB_LIST_SHOW = 'Show the list'
export const LAB_INPUTS = 'Inputs'
/** The name of the button that opens the inputs on a phone. */
export const LAB_CONTROLS = 'Controls'
export const LAB_INPUTS_RESET = 'Reset the inputs'
/** Off at first: the camera stays where the owner puts it. Shown where a scene would move it. */
export const LAB_CAMERA_FOLLOWS = 'Let the scene move the camera'
/** Off at first: a scene is seen as it would be. Shown where a scene has rings, grids or the like drawn over it. */
export const LAB_MARKS_SHOWN = 'Show the marks over the scene'
export const LAB_INPUTS_SHOW = 'Show the inputs'
export const LAB_INPUTS_HIDE = 'Hide the inputs'

export const LAB_CHANGE_LABEL = 'What to change'
export const LAB_CHANGE = 'Change it'
export const LAB_FIX = 'Fix it'
export const LAB_FIX_NOTE = 'It stopped with an error. Fix it tells the model the kind of error and the line, nothing else.'
export const LAB_STALE = 'The app was updated after this tab loaded, so an experiment may run wrong here. Reload the page before you ask for a fix.'
export const LAB_RELOAD = 'Reload'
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
/** How much the model has written in this stage: about, since a provider tells its own count only when the reply has ended. */
export const labWritten = (count: string) => `~${count} tokens`
export const labRate = (rate: string) => `${rate} tokens/s`
export const LAB_SPEED = 'Output rate'
export const LAB_SPEED_UNIT = 'tokens per second'
export const LAB_LOG = 'Build log'
export const LAB_LOG_TEXT = 'Steps and code'
export const LAB_LOG_SHOW = 'Show the build log'
export const LAB_LOG_HIDE = 'Hide the build log'
export const LAB_FOLLOW = 'Follow'
export const labAttempt = (n: number) => `attempt ${n}`
export const labQuiet = (since: string) => `No output from the model for ${since}. The request may have stalled: stop it and try again.`

export const LAB_MODELS = 'Models and tokens'
export const LAB_MODELS_COLUMNS = { model: 'Model', builds: 'Builds', in: 'Tokens in', out: 'Tokens out' } as const
export const LAB_MODELS_NOTE = 'For the experiments kept here, all their versions together. Deleting an experiment takes its share away.'
export const LAB_MODELS_ABOUT = '~ is in part an estimate from the length of the text: a build that was stopped early gets no count from its provider.'
export const labUncounted = (n: number) => `${n === 1 ? '1 build has' : `${n} builds have`} no count: made before the Lab counted tokens, or no model answered.`
export const LAB_MODEL_UNKNOWN = 'Not noted'
export const LAB_NO_COUNT = '—'
export const labBuilds = (builds: number, failed: number) => (failed ? `${builds} (${failed} failed)` : String(builds))
export const labAbout = (count: string, estimated?: boolean) => (estimated ? `~${count}` : count)
export const labTook = (model: string, tokens: string) => `${model} · ${tokens} tokens`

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

/** How many examples of each category are shown while none is chosen. */
export const LAB_EXAMPLES_EACH = 2
export const LAB_EXAMPLE_LIST: readonly LabExample[] = [
  { purpose: 'scene', title: 'Solar system', request: 'A 3D solar system: a glowing sun, the eight planets with their surfaces, Saturn and Uranus with rings, the main moons, an asteroid belt, a comet with a tail and a field of stars. Orbits move at their real speeds compared with each other; sizes and distances are made smaller, so say so. Press a planet to fly to it and read its facts. Sliders for the speed of time, a checkbox for orbits and names.' },
  { purpose: 'scene', title: 'Tsunami', request: 'A tsunami hits a great tropical island with mountains, bays, towns and fishing villages. The sea floor drops off steeply close to the shore, with no reef and no shallow shelf. The sea first draws back, then the wave comes in as a dark swell, breaks at the shore, floods the streets and fields, carries boats and wreckage inland and drains away. People run for high ground, birds take off, a stormy sky. Sliders for the wave\'s height from 1 to 100 metres, its length, the wind and the hour, and a button that sends one.' },
  { purpose: 'scene', title: 'Tsunami over a shallow reef', request: 'A tsunami hits a great tropical island with mountains, bays, towns and fishing villages. Off its beaches lies a shallow shelf 600 metres wide and 20 metres deep, a band of light turquoise water, with the deep sea beyond it; under the cliffs there is hardly any. The sea first draws back, then the wave slows over the shelf, grows steeper and breaks far out, floods the streets and fields, carries boats and wreckage inland and drains away. People run for high ground, birds take off, a stormy sky. Sliders for the wave\'s height from 1 to 100 metres, its length, the wind and the hour, and a button that sends one.' },
  { purpose: 'scene', title: 'Volcano', request: 'A volcano on a tropical island with jungle, beaches, villages and a harbour: it rumbles, then erupts with a tall ash cloud and lightning in it, stones thrown in arcs and glowing lava that runs down the slopes, sets trees alight and cools to dark rock. Boats leave the harbour, birds fly off. Sliders for the strength of the eruption, the wind and the hour of the day.' },
  { purpose: 'scene', title: 'Bouncing balls', request: 'A glass box in a bright workshop into which 40 balls of different kinds fall: rubber, steel, glass and beach balls, each bouncing, rolling and sinking by its own weight, knocking over a small tower of wooden blocks on the floor. A fan on one side blows the light ones about. Sliders for gravity, bounciness and the fan, and buttons to drop again and to shake the box.' },
  { purpose: 'scene', title: 'Lighthouse in a storm', request: 'A striped lighthouse with a keeper\'s cottage on a rocky islet at night in a great storm: big waves break against the rocks with tall spray, its beam sweeps through driving rain, lightning lights the clouds, a fishing boat fights the swell with its lamps on and the windows glow. Sliders for the height of the waves, the wind, how fast the lamp turns and the hour.' },
  { purpose: 'scene', title: 'A day over London', request: 'London seen from a slowly circling helicopter while a whole day passes: the Thames with its bridges and boats, parks, red buses and traffic, people in the streets, the sun rising and setting with turning shadows, windows and street lamps lighting at dusk and clouds drifting over. A slider for the time of day and one for how busy the city is.' },
  { purpose: 'scene', title: 'Earthquake in an old town', request: 'An earthquake in an old European town by a river, with a church tower, a market square full of stalls, narrow streets, a stone bridge and hills with farms around: people walk about, the ground shakes, houses sway and crack, chimneys and walls fall in clouds of dust, the river slops over its banks and it calms down again. A slider for the strength and a button that starts it.' },
  { purpose: 'scene', title: 'Steam engine', request: 'A detailed old steam locomotive with a tender and two carriages at a country station, with a platform, a signal, a water tower, waiting people and fields and hills behind. The wheels, rods and pistons move as the real ones do and steam puffs from the chimney in time with them; the train pulls out and passes. Sliders for the speed and the hour of the day, and a button for the whistle.' },
  { purpose: 'scene', title: 'Harbour with ships', request: 'A busy harbour town on a rocky coast: stone quays with cranes, containers and market stalls, houses climbing the hill, a lighthouse, a cruise ship, a cargo ship, sailing and fishing boats that ride the swell and leave wakes, gulls overhead and people working and walking on the quay. Sliders for the height of the waves, the wind and the time of day.' },
  { purpose: 'scene', title: 'Coral atoll', request: 'A chain of tropical islands with a coral atoll among them, seen from a low flight round them: a clear turquoise lagoon inside the reef and dark deep sea outside, white beaches, palms, huts on stilts with a jetty, boats at anchor, people on the sand, birds, and a seaplane that lands. A slider for the time of day and one for the weather.' },
  { purpose: 'scene', title: 'Lava meets the sea', request: 'A wild volcanic coast at dusk with black cliffs, jungle and a small village: streams of glowing lava pour down the slopes and over the cliffs into the sea, which boils up in tall steam, throws spray and builds new black land. Burning trees, drifting smoke and ash, a boat watching from a safe way off. Sliders for how much lava comes out and for the wind.' },
  { purpose: 'scene', title: 'Drop test', request: 'A tall test tower with a lift and a platform over a deep pool in a bright yard with a crowd watching: drop a bowling ball, a beach ball, a wooden crate, a stone or a glass bottle from a height of my choice and watch it fall, splash with a crown of water and sink, float or break by its real weight. Show the fall time and the speed as it hits, and keep a table of the drops.' },
  { purpose: 'scene', title: 'Dam break', request: 'A great dam at the head of a mountain valley with a river, forests, farms, a village with a church and a road with cars below it: the dam cracks and gives way, the water rushes down, floods the streets, carries crates, cars and trees with it and settles in the low fields while people flee uphill. Sliders for how full the lake is, how wide the breach is and the rain, and a button that breaks it.' },
  { purpose: 'scene', title: 'Wrecking ball', request: 'A busy city building site with fences, a yellow crane, trucks, containers and workers, among buildings: the crane swings a heavy wrecking ball into an old brick tower with windows and floors, bricks fly and pile up, dust rolls out and the workers stand back. Sliders for the ball\'s weight and how far it is pulled back, and buttons to let go and to build it again.' },
  { purpose: 'scene', title: 'Meteor strike', request: 'A meteor falls on London at dusk with its true size and power: the glowing trail, the flash, the fireball, the blast front that rolls through the streets, the crater, fires, falling buildings and a mushroom cloud, and what it flattens said in words. Inputs for its size from 20 to 1000 metres, speed, angle and what it is made of, and a button that sends it.' },
  { purpose: 'scene', title: 'Nuclear blast', request: 'A nuclear bomb goes off over a great city with a river, bridges, parks and traffic, to show what its power means: the flash, the fireball, the blast front, fires and the mushroom cloud, and how far houses fall, fires start and windows break said in words below the picture. A choice of real bombs from Hiroshima to the Tsar Bomba, and a button that sets it off.' },
  { purpose: 'scene', title: 'Savanna', request: 'A wide savanna in a golden evening with a water hole, a river, acacias, tall grass, rocks and far mountains: elephants with calves, giraffes, zebra-striped horses and deer walk, drink and graze, flocks of birds circle and two open trucks with people drive past on a dirt track, raising dust. A slider for the time of day and a button that startles the herds.' },
  { purpose: 'scene', title: 'Desert caravan', request: 'A caravan crossing a great desert from late afternoon into night: rolling dunes with rippled sand, camels walking in a line with their drivers on foot, an oasis with palms, a pool and tents, dry dead trees and cacti. A wind gets up into a sandstorm and dies down again, the sun sets and the stars come out. A slider for the wind and a button for the storm.' },
  { purpose: 'scene', title: 'Winter in the mountains', request: 'A high mountain range in winter with snowy peaks, rocky faces and dark conifer forests, a lodge and a few cabins with lit windows, deer and people walking in the snow. Snow falls, clouds drift past the summits and the light turns from a clear morning to a blizzard. Sliders for how hard it snows and for the wind.' },
  { purpose: 'scene', title: 'Down a river', request: 'A river running through a wooded valley: broadleaf and conifer forest on both banks, a village with a church and a timber jetty, cows and sheep in the meadows. Logs, rafts and small boats drift down on the current, and crates I drop in with a button float away. A slider for the time of day.' },
  { purpose: 'scene', title: 'Forest fire', request: 'A large forest of mixed trees with clearings, a stream and a few cabins, and deer and people in it. A fire starts where lightning strikes and spreads with the wind, tree by tree, with flames, sparks and thick smoke, leaving black ground behind, until rain comes. Sliders for the wind strength and direction, and a button that starts it again.' },
  { purpose: 'explain', title: 'Waves in a house', request: 'How Wi-Fi waves spread and bounce inside a house, on a floor plan seen from above. The router can be dragged to any room. Show the waves passing through doors, bouncing off walls and getting weaker, and how strong the signal is in each room. Inputs for the frequency (2.4 or 5 GHz) and what the walls are made of.' },
  { purpose: 'explain', title: 'How a language model reads', request: 'How a language model turns a sentence into its next word, step by step: tokens, embeddings, attention, layers and the chances of the next word. I type the sentence. A token can be chosen to see which others it looks at. A slider for the temperature changes the chances. It is a tiny made-up model; say so.' },
  { purpose: 'explain', title: 'Waves that meet', request: 'Two sources in water seen from above, sending round waves that add up and cancel out. Sliders for the distance between the sources and the wavelength. The sources can be dragged.' },
  { purpose: 'explain', title: 'A neural network learns', request: 'A small neural network that learns to separate two groups of points in a plane. Show the network with its weights as lines, the points, and the border it has found so far, as it trains. Inputs for the learning rate, the number of hidden neurons and the pattern of the points.' },
  { purpose: 'explain', title: 'Spread of an illness', request: '200 dots move about. One is ill at the start; an ill dot can infect one it touches and recovers after a while. Below, a chart draws how many are healthy, ill and recovered as time goes on. Sliders for the chance to infect and the time to recover.' },
  { purpose: 'explain', title: 'Phone signal in a city', request: 'How a phone mast covers a city in 3D: the mast can be moved, each building is coloured by how strong the signal is there, and tall buildings throw a shadow behind them. Inputs for the height of the mast, its power and the frequency, and how many buildings have good signal.' },
  { purpose: 'explain', title: 'Double pendulum', request: 'A double pendulum, simulated with its real equations. The end draws a trail that fades. Sliders for the two lengths and the two masses. A second pendulum in another colour starts a hundredth of a degree away, to show chaos.' },
  { purpose: 'explain', title: 'Sorting, side by side', request: 'Bubble sort, insertion sort, merge sort and quicksort run side by side on the same shuffled bars, one step at a time, with the number of comparisons under each. A Shuffle again button.' },
  { purpose: 'explain', title: 'Surface of a formula', request: 'A 3D surface of z = sin(a·x)·cos(b·y) over x and y from -5 to 5, coloured by height. Sliders for a and b change it at once.' },
  { purpose: 'explain', title: 'Molecules', request: 'A 3D ball-and-stick model of a molecule. A dropdown chooses water, methane, ammonia or benzene, with the right angles between the bonds. Colour the atoms by element and show which colour is which.' },
  { purpose: 'explain', title: 'Why there are tides', request: 'The earth and the moon in space, with the sea drawn as a bulge that follows the moon, and a harbour whose water rises and falls as the earth turns. A slider for the speed of time and a checkbox that adds the pull of the sun.' },
  { purpose: 'explain', title: 'Throwing a ball', request: 'A ball thrown across a flat field, drawn from the side, with its path, its speed arrows and a graph of height against time. The thrower can be dragged to set the angle and the speed. Inputs for air drag and for the earth, the moon or Mars.' },
  { purpose: 'explain', title: 'How a lock works', request: 'A cut-through of a pin tumbler lock: a key slides in, each pin rises to its height, and the cylinder turns only when all are right. A dropdown with a right key and two wrong ones.' },
  { purpose: 'code', title: 'Fractal', request: 'A function that draws the Mandelbrot set as a picture, coloured by how fast each point escapes. Sliders for the zoom, the place it looks at and the number of steps, which draw it again at once.' },
  { purpose: 'code', title: 'Prime numbers', request: 'Code that finds the prime numbers up to a limit with a sieve, and prints how many there are, the last ten and the time it took. In an editor, so that I can change it and run it again.' },
  { purpose: 'code', title: 'Guess the number', request: 'A small game in the terminal: the program thinks of a number from 1 to 100, asks me for a guess, says higher or lower, and counts my tries. It asks at the end whether to play again.' },
  { purpose: 'code', title: 'Game of life', request: 'Conway\'s Game of Life printed in the terminal, one generation after another with a short wait between them, on a small board that starts with a glider. The size, the wait and the start are easy to change at the top of the code.' },
  { purpose: 'code', title: 'Secret messages', request: 'A Caesar cipher: it asks for a message and a shift, prints the secret message, then breaks it again without the shift by counting letters, and shows how sure it is.' },
  { purpose: 'code', title: 'Eight queens', request: 'Code that places eight queens on a chessboard so that none attacks another, with backtracking. Print the first solution as a board, how many solutions there are and how many positions were tried. The size of the board is easy to change.' },
  { purpose: 'code', title: 'Loan calculator', request: 'Code that works out a loan: the monthly payment, the total interest and a table with one line for each year. The amount, the rate and the years are at the top, and it then compares paying a little more each month.' },
  { purpose: 'code', title: 'Maze', request: 'Code that carves a random maze and then finds the way through it, drawing each step of both as a picture. Sliders for the size and the speed.' },
  { purpose: 'code', title: 'Flock of birds', request: 'A flock of birds drawn as a picture, each following three simple rules about its neighbours. Sliders for how strongly each rule pulls, and the number of birds.' },
  { purpose: 'code', title: 'Falling sand', request: 'A falling sand toy drawn as a picture: sand, water and stone poured from the top, each moving by its own simple rule. Sliders for how much of each is poured.' },
]

/** The longest name of a place that is looked up for a city, and what the page says under a city, whose words are the page's own and not the experiment's. */
export const CITY_PLACE_MAX = 80
export const CITY_OF = (label: string) => `The city is ${label}, from the map. Heights the map does not know, windows and most colours are made up.`
const CITY_INVENTED = 'so the city here is an invented one.'
export const CITY_NOT_FOUND = (place: string) => `The map knows no place called ${place}, ${CITY_INVENTED}`
export const CITY_FEW = (label: string) => `The map has hardly any buildings for ${label}, ${CITY_INVENTED}`
export const CITY_NOT_READ = (place: string, why: string) => `The map of ${place} could not be read (${why}), ${CITY_INVENTED}`
