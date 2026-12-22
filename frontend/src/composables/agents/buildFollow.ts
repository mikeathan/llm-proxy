import { ScriptsService } from '../../services/agents/scriptsService'
import { HttpError } from '../../services/httpClient'
import { toAgentsTools, toWorkspaceAssistant } from '../../router/routes'
import { markBuilding } from '../../utils/assistant/buildingSessions'
import type { BuildEndItem } from '../../types/notifications'
import type { FollowedBuild } from '../../types/agentHousekeeping'

// A build runs in the core for minutes, longer than an owner looks at its card. While a card shows it, the card follows it (useBuildWatch); when the last
// one leaves, this takes over: it asks now and then until the build ends, takes the "Building" mark off its conversation, and puts the result in the bell.
// Module state on purpose: it outlives every page. Started once from main.ts, which gives it the bell.
const FOLLOW_MS = 5000
/** So many failed reads in a row (the service is down, or the owner signed out) and it is let go. */
const MAX_FAILURES = 24

const shown = new Map<string, number>()
/** The chat each build was asked for in: a card on the Panels page does not know it, and must not lose it for the one that does. */
const chats = new Map<string, FollowedBuild>()
const followed = new Map<string, ReturnType<typeof setTimeout>>()
let publish: (items: BuildEndItem[]) => void = () => undefined

export function startBuildFollow(bell: { publishBuilds: (items: BuildEndItem[]) => void }): void {
  publish = bell.publishBuilds
}

/** A card shows this build now, so nobody else has to follow it. */
export function holdBuild(build: FollowedBuild): void {
  shown.set(build.id, (shown.get(build.id) ?? 0) + 1)
  if (build.conversationId) chats.set(build.id, build)
  letGo(build.id)
}

/** The build as the chat it was asked for in knows it, when a card of that chat was seen. */
const asAsked = (build: FollowedBuild): FollowedBuild => chats.get(build.id) ?? build

/** Marks, or stops marking, the chat a build was asked for in as building, whichever card saw it. */
export function markFollowed(build: FollowedBuild, building: boolean): void {
  markBuilding(asAsked(build).conversationId, building)
}

/** A card that showed the build is gone. The last one hands it over when it is still running. */
export function releaseBuild(build: FollowedBuild, running: boolean): void {
  const left = (shown.get(build.id) ?? 1) - 1
  if (left > 0) {
    shown.set(build.id, left)
    return
  }
  shown.delete(build.id)
  if (!running) chats.delete(build.id)
  else if (!followed.has(build.id)) again(asAsked(build), 0)
}

function letGo(id: string): void {
  clearTimeout(followed.get(id))
  followed.delete(id)
}

function again(build: FollowedBuild, failures: number): void {
  followed.set(build.id, setTimeout(() => void look(build, failures), FOLLOW_MS))
}

async function look(build: FollowedBuild, failures: number): Promise<void> {
  try {
    const view = await ScriptsService.build(build.id)
    if (!followed.has(build.id)) return // a card took it back meanwhile
    if (view.state === 'waiting' || view.state === 'building') {
      markBuilding(build.conversationId, true)
      again(build, 0)
      return
    }
    end(build)
    publish([endOf(build, view.state === 'ready' ? 'ready' : 'failed')])
  } catch (e) {
    if (!followed.has(build.id)) return
    if ((e instanceof HttpError && e.status === 404) || failures + 1 >= MAX_FAILURES) end(build)
    else again(build, failures + 1)
  }
}

function end(build: FollowedBuild): void {
  letGo(build.id)
  chats.delete(build.id)
  markBuilding(build.conversationId, false)
}

/** What the bell lists: a build asked for in a chat leads to that chat, one started on a page of Agents, Tools to that page. */
function endOf(build: FollowedBuild, outcome: BuildEndItem['outcome']): BuildEndItem {
  const chat = !!build.conversationId && !!build.workspace
  return {
    id: `build|${build.id}`,
    kind: 'build',
    builds: build.builds,
    title: build.title,
    outcome,
    ...(chat ? { conversationId: build.conversationId } : {}),
    target: chat ? toWorkspaceAssistant(build.workspace, build.conversationId) : toAgentsTools(build.builds === 'widget' ? 'panels' : 'scripts'),
    destination: chat ? 'workspaces' : 'agents',
  }
}
