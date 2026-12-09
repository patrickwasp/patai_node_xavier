// What needs an owner (patai_docs design/node-ui/plan.md, step 4, layout 2), counted on the person button, on Console and
// on Status. Each is a thing an owner has to do something about, not a passing state: a node starting or shutting down,
// or a report a little late, isn't counted.

import type { Report } from "./report.ts"

export type Need = "health" | "update" | "backup"

/** What the count reads: the node's report, the running release, and the Updates and Backups answers, any of which
 * may be missing when its request failed. */
export type NeedsInput = {
  report: Report | null
  release: string
  /** From GET /api/v1/updates. */
  updates: { check: { offered?: string } | null; installing: boolean; busy: boolean } | null
  /** From GET /api/v1/backups. */
  backups: { last: { state: string } | null } | null
  /** Used over size at which a disk counts as nearly full (lib/health.ts DISK_FULL). */
  full: number
}

/** The node isn't well in a way an owner has to act on: a part stopped, a disk nearly full or needing an answer, the
 * NVMe missing, or the app running and not answering. */
function unwell(report: Report, full: number): boolean {
  if (report.failed.length > 0 || report.state === "degraded") return true
  if (report.disks.some(({ disk }) => disk.size > 0 && disk.used / disk.size >= full)) return true
  if (report.workload?.state === "running" && report.workload.healthy === false) return true
  if (report.dataState === "undecided" || report.dataState === "foreign" || report.dataState === "unmounted") return true
  return report.nvmePresent === false
}

export function needsOf({ report, release, updates, backups, full }: NeedsInput): Need[] {
  const needs: Need[] = []
  if (report && unwell(report, full)) needs.push("health")
  const offered = updates?.check?.offered
  // A release ready to install, or installed and waiting for a restart; not one on its way in.
  if (updates && offered && offered !== release && !updates.installing && !updates.busy) needs.push("update")
  if (backups?.last?.state === "failed") needs.push("backup")
  return needs
}
