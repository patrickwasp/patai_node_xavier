// What needs an owner (patai_docs design/node-ui/status-plan.md): one list, worst first. The count in the bar is how
// many there are, Status shows them, and a page an item is fixed on says the same words. Each is a thing an owner has to
// do something about. A passing state isn't one: the node starting or shutting down, or its report a little late.
import { bytes, capitalise, duration, when } from "./format.ts"
import { appTitle } from "./labels.ts"
import type { Report } from "./report.ts"
import { type ReleaseInput, releaseState } from "./updates.ts"

/** How a state is shown: `warn` and `bad` have a colour, and always an icon and words. */
export type Level = "good" | "warn" | "bad" | "unknown"

export type Need = {
  id: "part" | "disk" | "domain" | "app" | "backup" | "clock" | "checks" | "update"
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
  updates: ReleaseInput | null
  /** From GET /api/v1/backups. */
  backups: { last: { state: string; updated_at: string } | null } | null
  /** From GET /api/v1/domain. */
  domain: { warn: boolean; name?: string; not_after?: string } | null
  now: number
}

/** Used over size at which the data disk is nearly full. */
export const DISK_FULL = 0.95
/** A node takes a little while to reach a time server after a start, and that isn't worth a word. */
const CLOCK_GRACE_S = 300
const CHECKS_FAILING_MS = 7 * 86_400_000
/** A channel that has never worked has no date to count from. Up this long, the node has tried it about four times. */
const NEVER_CHECKED_S = 86_400
const DAY_MS = 86_400_000

/** Parts of the node by their systemd names, for those an owner knows by a name, and the log each writes to. */
const PARTS: [RegExp, string, string][] = [
  [/^(patai-workload|docker|containerd)/, "Apps", "workloads"],
  [/^patai-data-/, "Data disk", "workloads"],
  [/^patai-update/, "Updates", "updates"],
  [/^patai-restore/, "Backups", "all"],
  [/^(patai-(network|firewall)|systemd-(networkd|resolved|timesyncd))/, "Network", "network"],
  [/^tailscaled/, "Remote access", "all"],
  [/^patai-power-mode/, "Power mode", "power"],
  [/^patai-screen/, "The node's screen", "console"],
]

const DATA_DISK: Record<string, string> = {
  undecided: "Has data from before: keep it or erase it",
  foreign: "Isn't set up",
  unmounted: "Didn't start: apps can't run",
}

function partsOf(report: Report): Need[] {
  const named = new Map<string, Need>()
  for (const unit of report.failed) {
    // One nobody has a name for goes by its own, so that whoever helps knows where to look.
    const [, what, log] = PARTS.find(([pattern]) => pattern.test(unit)) ?? [null, unit.replace(/\.service$/, ""), "all"]
    const href = log === "all" ? "/logs/" : `/logs/?source=${log}`
    named.set(what, { id: "part", level: "bad", what, line: "Stopped working", href })
  }
  if (named.size === 0 && report.state === "degraded") {
    return [{ id: "part", level: "bad", what: "The node", line: "A part stopped", href: "/logs/" }]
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
  const partly = workload?.state === "partly running"
  if (!workload || !(partly || (workload.state === "running" && workload.healthy === false))) return null
  // The report says one of them isn't answering, not which: Apps does.
  const one = workload.apps.length > 1 ? null : (workload.apps[0] ?? workload.stack)
  return {
    id: "app",
    level: "warn",
    what: one ? appTitle(one) : "An app",
    line: partly ? "Partly running" : "Isn't answering",
    href: one ? `/apps/${encodeURIComponent(one)}/` : "/apps/",
  }
}

/** A release waiting for a restart, or ready to install. Not one on its way in. */
function updateOf({ updates, release }: NeedsInput): Need | null {
  const now = updates && releaseState(updates, release)
  const need = (line: string): Need => ({ id: "update", level: "unknown", what: "Update", line, href: "/updates/" })
  if (now?.kind === "waiting") return need(now.version ? `Restart to finish ${now.version}` : "Restart to finish it")
  return now?.kind === "offered" ? need(`${now.version} is ready`) : null
}

export function needsOf(input: NeedsInput): Need[] {
  const { report, backups, domain, now } = input
  const needs: (Need | null)[] = []
  if (report) {
    const parts = partsOf(report)
    // With what runs them stopped, an app that doesn't answer is the same thing twice.
    needs.push(...parts, diskOf(report), parts.some((part) => part.what === "Apps") ? null : appOf(report))
    const uptime = report.uptime ?? 0
    if (report.clockSynced === false && !report.clockSet && uptime > CLOCK_GRACE_S) {
      needs.push({ id: "clock", level: "warn", what: "Clock", line: "The node doesn't know the date", href: "/system/clock/" })
    }
    if (report.channel && report.lastCheck?.ok === false) {
      const worked = Date.parse(report.lastSuccess ?? "")
      const never = Number.isNaN(worked)
      if (never ? uptime > NEVER_CHECKED_S : now - worked > CHECKS_FAILING_MS) {
        const line = never ? "The update channel has never worked" : `Not checked for ${duration((now - worked) / 1000)}`
        needs.push({ id: "checks", level: "warn", what: "Updates", line, href: "/updates/" })
      }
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
