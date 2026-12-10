// The Logs page's pieces that aren't markup: what a look asks the node for, and how a start is named.
import { readStatus } from "#lib/report.ts"
import { resource } from "#lib/state/cache.svelte.ts"
import type { LogBoot } from "#lib/types.ts"

/** How many lines a look asks for, and then each "Show more". The API gives at most the last. */
export const COUNTS = [200, 1000, 2000]
/** Following stops keeping the oldest past this, so a busy log can't fill the browser. */
export const KEEP = 5000
/** Where following an app's output starts when it has printed nothing yet. */
export const EPOCH = "1970-01-01T00:00:00Z"
/** The audit trail's first page, as the Audit page's _gets asks for it. */
export const AUDIT_PAGE = 50
export const AUDIT_FIRST = "/api/v1/audit?limit=50"

/** A GET's answer as it is now: asked again and waited for unless it's only just come. A log or the trail shown from
 * memory would hide what happened since, so a revisit waits for them rather than taking them in under someone reading. */
export async function needFresh(path: string): Promise<void> {
	const r = resource(path)
	if (!r.loaded || Date.now() - r.checked > 2_000) await r.refresh()
}

export const timeFormat = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" })
const dayFormat = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" })

export function bootLabel(boot: LogBoot): string {
	if (boot.index === 0) return "This start"
	const from = boot.first ? new Date(boot.first) : null
	const to = boot.last ? new Date(boot.last) : null
	const span =
		from && to && !Number.isNaN(from.getTime())
			? ` · ${dayFormat.format(from)} ${timeFormat.format(from)} to ${timeFormat.format(to)}`
			: ""
	return `${boot.index === -1 ? "The start before" : `${-boot.index} starts ago`}${span}`
}

/** What a look is, besides its log and how many lines. */
export type Look = { important: boolean; output: boolean; stack: string | null; boot: string }

/** A look's query: extra first, as the page's _gets have it. */
export function lookQuery(extra: Record<string, string>, look: Look): string {
	const params = new URLSearchParams(extra)
	if (look.important) params.set("important", "1")
	if (look.output && look.stack) params.set("stack", look.stack)
	if (!look.output && look.boot) params.set("boot", look.boot)
	return params.toString()
}

export function linesPath(source: string, count: number, look: Look): string {
	return `/api/v1/logs/${source}?${lookQuery({ count: String(count) }, look)}`
}

/** What the address asks for. A link can open an app's output: /logs/?source=output&app=<app>. */
export function asked(query: Pick<URLSearchParams, "get">): { output: boolean; linked: string | null } {
	return { output: query.get("source") === "output", linked: query.get("app") || null }
}

/** The app whose output is shown: the one a link named, or else the first that's on. */
export function stackOf(linked: string | null, status: unknown): string | null {
	return linked ?? (status === undefined ? null : (readStatus(status).report?.workload?.stack ?? null))
}

/** The first look's GET, from the address and the status; null when there's nothing to ask, an app's output with no
 * app on. */
export function firstLines(query: Pick<URLSearchParams, "get">, status: unknown): string | null {
	const { output, linked } = asked(query)
	const stack = stackOf(linked, status)
	if (output && !stack) return null
	return linesPath(output ? "output" : "all", COUNTS[0], { important: false, output, stack, boot: "" })
}
