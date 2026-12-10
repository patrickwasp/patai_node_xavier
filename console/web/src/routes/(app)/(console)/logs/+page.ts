import { firstLines, needFresh } from "#lib/components/logs/logs.ts"
import { usable } from "#lib/state/node.svelte.ts"
import { fillAll } from "#lib/routes.ts"
import { need, resource } from "#lib/state/cache.svelte.ts"

// The index, the status (which app's output a link without one means), and the first 200 lines: the whole journal, or
// the app's output a link asks for (/logs/?source=output&app=<app>).
export const _gets = [
	"/api/v1/logs",
	"/api/v1/status",
	"/api/v1/logs/all?count=200",
	"/api/v1/logs/output?count=200&stack={app}",
]

export async function load({ url }: { url: URL }) {
	if (!usable()) return {}
	await need(...fillAll(_gets, url.searchParams))
	// An app's output with no ?app= is the running app's, which only the status says.
	const lines = firstLines(url.searchParams, resource("/api/v1/status").data)
	if (lines) await needFresh(lines)
	return {}
}
