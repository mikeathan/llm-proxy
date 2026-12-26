import type { DeepCheck, DeviceGroup, DeviceProblems, FindingsReport, ProblemGroup, ReportSummary, ScanFinding } from '../../types/netaudit'
import { HOST_CHANGES_TITLE } from '../../constants/netaudit'
import { deviceId } from './deviceRef'
import { isCheck, severityRank } from './friendly'

// What a report means for the person reading it. A finding needs a look when the latest scan showed it for the first
// time or with a different version, and nobody has accepted it. On the first scan nothing is "new": the open ports are
// the baseline to compare the next scan with, so only the problems a check found need a look.
export function summarize(report: FindingsReport): ReportSummary {
  const baseline = !!report.first_scan
  const open = report.findings.filter((f) => !f.accepted)
  const isNew = (f: ScanFinding) => f.new && !(baseline && !isCheck(f))
  const added = open.filter(isNew)
  const changed = open.filter((f) => f.changed && !isNew(f))
  const worstFirst = (a: { severity: string }, b: { severity: string }) => severityRank(b.severity) - severityRank(a.severity)
  const problems = open.filter(isCheck).sort(worstFirst)
  return {
    baseline,
    // A new or changed finding needs a look once; a problem a check found keeps needing one until it is accepted.
    needLook: open.filter((f) => isNew(f) || f.changed || isCheck(f)).sort(worstFirst),
    problems,
    added,
    changed,
    accepted: report.findings.filter((f) => f.accepted),
    resolved: report.resolved,
    problemGroups: groupProblems(problems),
  }
}

/** How long an audit keeps carrying a deep finding (the server's rule); a stored result older than this is no longer shown as a problem. */
const DEEP_CARRY_DAYS = 90

/**
 * The problems of the stored deep checks that the latest audit report does not carry yet. An audit carries a deep finding
 * into its report on its next run, only while the device answered the last scan and the port is still open and for 90 days (and then it is
 * an ordinary finding, with a key to accept it by), so this lists the same ones: a finding the report already has is not
 * listed twice, and one whose port the scan no longer sees open is not listed. Until carried it is read-only and dated.
 */
export function deepProblemsOf(report: FindingsReport, checks: readonly DeepCheck[], now: number = Date.now()): ScanFinding[] {
  const proto = (f: { proto?: string }) => f.proto || 'tcp'
  const id = (f: { device: string; port?: number; proto?: string; check: string }) => `${f.device}|${f.port}|${proto(f)}|${f.check}`
  const skipped = new Set(report.unscanned)
  const carried = new Set(report.findings.map(id))
  const open = new Set(report.findings.filter((f) => !isCheck(f)).map((f) => `${f.device}|${f.port}|${proto(f)}`))
  const fresh = (at: string) => now - Date.parse(at) <= DEEP_CARRY_DAYS * 86_400_000
  return checks
    .filter((c) => fresh(c.at))
    .flatMap((c) =>
      c.findings
        .filter((f) => !carried.has(id(f)) && open.has(`${f.device}|${f.port}|${proto(f)}`) && !skipped.has(f.device))
        .map((f): ScanFinding => ({ ...f, key: `deep:${f.device}:${f.port}:${f.check}`, new: false, changed: false, accepted: false, deep_at: c.at })),
    )
    .sort((a, b) => severityRank(b.severity) - severityRank(a.severity))
}

const UNTITLED = 'A check found a problem'

/**
 * What makes two findings one kind: the check and the advice. A router, a camera and a computer can fail the same check and need
 * different steps, and a group writes its steps once, so places with different steps are different groups.
 */
const kindId = (f: ScanFinding): string => JSON.stringify([f.check, f.check_title ?? '', f.fix ?? '', f.guide?.steps ?? []])

/** One group per check and advice, worst first; within a group the worst place first, then in the order the scan listed them. */
export function groupProblems(problems: readonly ScanFinding[]): ProblemGroup[] {
  const groups = new Map<string, ProblemGroup>()
  for (const f of problems) {
    const id = kindId(f)
    const group = groups.get(id) ?? { id, check: f.check, title: f.check_title || f.evidence || UNTITLED, severity: f.severity, fix: f.fix ?? '', items: [] }
    group.items.push(f)
    if (severityRank(f.severity) > severityRank(group.severity)) group.severity = f.severity
    groups.set(id, group)
  }
  const worstFirst = (a: { severity: string }, b: { severity: string }) => severityRank(b.severity) - severityRank(a.severity)
  return [...groups.values()].sort(worstFirst).map((g) => ({ ...g, items: [...g.items].sort(worstFirst) }))
}

/** The lowest severity that always needs the reader; anything below it is a note unless it is new or changed. */
const NEEDS_YOU_SEVERITY = 'medium'

/**
 * Splits the problem kinds into what needs the reader and what is only a note. A kind needs the reader when its worst place is
 * medium or worse, or when any of its places is new or changed (it just appeared, so look once). A kind stays whole on one side.
 * Order inside each side is the order given (worst first).
 */
export function splitProblems(groups: readonly ProblemGroup[]): { needsYou: ProblemGroup[]; notes: ProblemGroup[] } {
  const needs = (g: ProblemGroup) => g.items.some(needsYou)
  return { needsYou: groups.filter(needs), notes: groups.filter((g) => !needs(g)) }
}

/**
 * The problems grouped by device, the device with the worst problem first, and each device's worst problem first. `self` is the addresses this
 * computer holds, so what a scan found on them and what this program found on the computer itself are one device.
 */
export function groupProblemsByDevice(problems: readonly ScanFinding[], self: readonly string[] = []): DeviceProblems[] {
  const worstFirst = (a: { severity: string }, b: { severity: string }) => severityRank(b.severity) - severityRank(a.severity)
  const groups = new Map<string, ScanFinding[]>()
  for (const f of problems) {
    const id = deviceId(f.device, self)
    groups.set(id, [...(groups.get(id) ?? []), f])
  }
  return [...groups].map(([device, found]) => {
    const items = found.sort(worstFirst)
    return { device, severity: items[0]!.severity, items }
  }).sort(worstFirst)
}

/** The checks of the host watch that each follow one place (scheduled jobs, startup services, DNS…): the same event, seen in several places. */
const HOST_CHANGE_PREFIX = 'host_changed_'
const HOST_CHANGES = 'host_changed'

/** The kinds of problem of one device. Several changed places of this computer are one kind with a line for each. */
export function groupDeviceKinds(problems: readonly ScanFinding[]): ProblemGroup[] {
  const groups = groupProblems(problems)
  const changes = groups.filter((g) => g.check.startsWith(HOST_CHANGE_PREFIX))
  if (changes.length < 2) return groups
  const merged: ProblemGroup = { id: HOST_CHANGES, check: HOST_CHANGES, title: HOST_CHANGES_TITLE, severity: changes[0]!.severity, fix: '', items: changes.flatMap((g) => g.items) }
  return groups.flatMap((g) => (g === changes[0] ? [merged] : changes.includes(g) ? [] : [g]))
}

/** Whether a problem needs the reader, by itself: medium or worse, or it just appeared. */
export const needsYou = (f: ScanFinding): boolean => severityRank(f.severity) >= severityRank(NEEDS_YOU_SEVERITY) || f.new || f.changed

/** The part of a report that is about one device (by its one id). */
export function reportForDevice(report: FindingsReport, device: string, self: readonly string[] = []): FindingsReport {
  const id = deviceId(device, self)
  const mine = (d: string) => deviceId(d, self) === id
  return {
    ...report,
    findings: report.findings.filter((f) => mine(f.device)),
    resolved: report.resolved.filter((f) => mine(f.device)),
    unscanned: report.unscanned.filter(mine),
    ...(report.up ? { up: report.up.filter(mine) } : {}),
  }
}

/** The evidence line every place of a kind says, so a card can say it once; empty when there is one place or the places differ. */
export function sharedEvidence(items: readonly ScanFinding[]): string {
  const first = items[0]?.evidence ?? ''
  return items.length > 1 && first !== '' && items.every((f) => f.evidence === first) ? first : ''
}

/** Items grouped by device, in the order the devices first appear. */
export function groupByDevice<T extends { device: string }>(items: readonly T[]): DeviceGroup<T>[] {
  const groups = new Map<string, DeviceGroup<T>>()
  for (const item of items) {
    const group = groups.get(item.device) ?? { device: item.device, items: [] }
    group.items.push(item)
    groups.set(item.device, group)
  }
  return [...groups.values()]
}

/** The devices that answered the scan and have no open port or problem in the report: they are in no other list. Empty for a server that does not name them. */
export function quietDevices(report: Pick<FindingsReport, 'up' | 'findings'>): string[] {
  const listed = new Set(report.findings.map((f) => f.device))
  return (report.up ?? []).filter((d) => !listed.has(d))
}
