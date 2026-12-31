// What needs an owner (patai_docs design/node-ui/status-plan.md): one list, worst first. The count in the bar is how
// many there are, Status shows them, and a page an item is fixed on says the same words. Each is a thing an owner has to
// do something about. A passing state isn't one: the node starting or shutting down, or its report a little late.
import { bytes, capitalise, duration, when } from "./format.ts"
import { appTitle } from "./labels.ts"
import type { Report } from "./report.ts"

/** How a state is shown: `warn` and `bad` have a colour, and always an icon and words. */
export type Level = "good" | "warn" | "bad" | "unknown"

export type Need = {
  id: "part" | "disk" | "domain" | "app" | "backup" | "clock" | "memory" | "checks" | "update"
  level: "bad" | "warn" | "unknown"
  /** What it is, in the owner's words. */
  what: string
  /** What happened to it. */
  line: string
  /** The page it's fixed on. */
  href: string
}

/** What the list reads: the node's report and running release, and answers an owner's pages already have. Any may be
 * missing, not here yet or refused, and then nothing is said of it. */
export type NeedsInput = {
  report: Report | null
  release: string
  /** From GET /api/v1/updates. */
  updates: {
    check: { offered?: string } | null
    installing: boolean
    busy: boolean
    slots: { version: string; booted: boolean; primary: boolean }[]
  } | null
  /** From GET /api/v1/backups. */
  backups: { last: { state: string; updated_at: string } | null } | null
  /** From GET /api/v1/domain. */
  domain: { warn: boolean; name?: string; not_after?: string } | null
  /** From GET /api/v1/resources. */
  memory: { memory_used: number; memory_total: number } | null
  now: number
}

/** Used over size at which the data disk is nearly full. */
export const DISK_FULL = 0.95
/** Memory this full means an app is likely to be refused a start. */
export const MEMORY_FULL = 0.92
/** A node takes a little while to reach a time server after a start, and that isn't worth a word. */
const CLOCK_GRACE_S = 300
const CHECKS_FAILING_MS = 7 * 86_400_000
const DAY_MS = 86_400_000

/** Parts of the node by their systemd names, for those an owner knows by a name. */
const PARTS: [RegExp, string][] = [
  [/^(patai-workload|docker|containerd)/, "Apps"],
  [/^patai-data-/, "Data disk"],
  [/^patai-update/, "Updates"],
  [/^patai-restore/, "Backups"],
  [/^(patai-(network|firewall)|systemd-(networkd|resolved|timesyncd))/, "Network"],
  [/^tailscaled/, "Remote access"],
  [/^patai-power-mode/, "Power mode"],
  [/^patai-screen/, "The node's screen"],
]

const A_PART = "A part stopped"

const DATA_DISK: Record<string, string> = {
  undecided: "Has data from before: keep it or erase it",
  foreign: "Isn't set up",
  unmounted: "Didn't start: apps can't run",
}

function partsOf(report: Report): Need[] {
  const named = new Map<string, Need>()
  for (const unit of report.failed) {
    const what = PARTS.find(([pattern]) => pattern.test(unit))?.[1] ?? "The node"
    named.set(what, { id: "part", level: "bad", what, line: what === "The node" ? A_PART : "Stopped working", href: "/logs/" })
  }
  if (named.size === 0 && report.state === "degraded") {
    return [{ id: "part", level: "bad", what: "The node", line: A_PART, href: "/logs/" }]
  }
  return [...named.values()]
}

function diskOf(report: Report): Need | null {
  const need = (line: string, href = "/system/disk/"): Need => ({ id: "disk", level: "warn", what: "Data disk", line, href })
  const state = DATA_DISK[report.dataState ?? ""]
  if (state) return need(state)
  if (report.nvmePresent === false) return need("Not found: apps can't run")
  const full = report.disks.find(({ disk }) => disk.used / disk.size >= DISK_FULL)
  if (!full) return null
  const { size, used } = full.disk
  const line = `${Math.floor((used / size) * 100)}% full, ${bytes(Math.max(0, size - used))} left`
  return full.key === "data"
    ? need(line, "/apps/")
    : { id: "disk", level: "warn", what: `Storage: ${full.label}`, line, href: "/status/machine/" }
}

function appOf(report: Report): Need | null {
  const workload = report.workload
  if (!workload || workload.state !== "running" || workload.healthy !== false) return null
  // The report says one of them isn't answering, not which: Apps does.
  const one = workload.apps.length > 1 ? null : (workload.apps[0] ?? workload.stack)
  return {
    id: "app",
    level: "warn",
    what: one ? appTitle(one) : "An app",
    line: "Isn't answering",
    href: one ? `/apps/${encodeURIComponent(one)}/` : "/apps/",
  }
}

/** A release waiting for a restart, or ready to install. Not one on its way in. */
function updateOf({ updates, release }: NeedsInput): Need | null {
  if (!updates || updates.installing || updates.busy) return null
  const need = (line: string): Need => ({ id: "update", level: "unknown", what: "Update", line, href: "/updates/" })
  const waiting = updates.slots.find((slot) => slot.primary && !slot.booted)
  if (waiting) return need(waiting.version ? `Restart to finish ${waiting.version}` : "Restart to finish it")
  const offered = updates.check?.offered
  return offered && offered !== release ? need(`${offered} is ready`) : null
}

export function needsOf(input: NeedsInput): Need[] {
  const { report, backups, domain, memory, now } = input
  const needs: (Need | null)[] = []
  if (report) {
    needs.push(...partsOf(report), diskOf(report), appOf(report))
    if (report.clockSynced === false && !report.clockSet && (report.uptime ?? 0) > CLOCK_GRACE_S) {
      needs.push({ id: "clock", level: "warn", what: "Clock", line: "The node doesn't know the date", href: "/system/clock/" })
    }
    const worked = Date.parse(report.lastSuccess ?? "")
    if (report.channel && report.lastCheck?.ok === false && now - worked > CHECKS_FAILING_MS) {
      const ago = duration((now - worked) / 1000)
      needs.push({ id: "checks", level: "warn", what: "Updates", line: `Not checked for ${ago}`, href: "/updates/" })
    }
  }
  if (domain?.warn) {
    const urgent = domain.not_after !== undefined && Date.parse(domain.not_after) - now < DAY_MS
    needs.push({
      id: "domain",
      level: urgent ? "bad" : "warn",
      what: domain.name ?? "Your own name",
      line: "Its certificate isn't renewing",
      href: "/system/domain/",
    })
  }
  if (backups?.last?.state === "failed") {
    const at = when(backups.last.updated_at)
    needs.push({ id: "backup", level: "warn", what: "Backups", line: `The last one failed${at ? `, ${at}` : ""}`, href: "/backups/" })
  }
  if (memory && memory.memory_total > 0 && memory.memory_used / memory.memory_total >= MEMORY_FULL) {
    const left = bytes(Math.max(0, memory.memory_total - memory.memory_used))
    needs.push({ id: "memory", level: "warn", what: "Memory", line: `Nearly full, ${left} left`, href: "/apps/" })
  }
  needs.push(updateOf(input))
  const order = { bad: 0, warn: 1, unknown: 2 }
  return needs.filter((need) => need !== null).sort((a, b) => order[a.level] - order[b.level])
}

/** A report older than this means patai-report has stopped writing them. It writes one a minute. */
export const STALE_AFTER_S = 180

/** The line under Status's figures: when they're from, or the passing state the node is in. */
export function reportedLine(report: Report | null, age: number | null, clock: (iso: string) => string): string {
  if (!report) return "The first report comes within a minute of starting."
  if (age !== null && age > STALE_AFTER_S) return `Last reported ${duration(age)} ago.`
  if (report.state === "starting" || report.state === "initializing") return "Starting."
  if (report.state === "stopping" || report.state === "maintenance") return "Shutting down."
  return report.generated ? capitalise(`reported at ${clock(report.generated)}.`) : ""
}
