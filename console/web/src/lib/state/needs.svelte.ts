// How many things need an owner (patai_docs design/node-ui/plan.md, step 4, layout 2), from the answers the bar's
// first data brings: Status, Updates and Backups. Nothing shows while all is well.
import { DISK_FULL } from "../health.ts"
import { needsOf, type NeedsInput } from "../needs.ts"
import { readStatus } from "../report.ts"
import { resource } from "./cache.svelte.ts"
import { identity } from "./node.svelte.ts"

export function needsCount(): number {
	const status = resource<unknown>("/api/v1/status").data
	const updates = resource<NeedsInput["updates"]>("/api/v1/updates").data ?? null
	const backups = resource<NeedsInput["backups"]>("/api/v1/backups").data ?? null
	const report = status === undefined ? null : readStatus(status).report
	return needsOf({ report, release: identity().data?.release ?? "", updates, backups, full: DISK_FULL }).length
}
