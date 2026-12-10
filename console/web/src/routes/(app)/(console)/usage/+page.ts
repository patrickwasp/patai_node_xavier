import { all, overviewPaths } from "#lib/components/usage/paths.ts"
import { usable } from "#lib/state/node.svelte.ts"
import { need } from "#lib/state/cache.svelte.ts"
import { readView } from "#lib/usage.ts"

// The view as it starts (lib/usage.ts, DEFAULT_VIEW): the node puts these in the page. The view is in the address
// (?period=12m becomes months=12), so load asks for the one asked for, and a change of view waits here for its numbers
// while the page shows the last ones (components/usage/view.svelte.ts).
export const _gets = [
	"/api/v1/people",
	"/api/v1/usage?days=30&by=app,who,model,where",
	"/api/v1/usage?days=30&by=day,app",
]

export async function load({ url }: { url: URL }) {
	if (!usable()) return {}
	await need(...all(overviewPaths(readView(url.searchParams))))
	return {}
}
