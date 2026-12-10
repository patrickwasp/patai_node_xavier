import { all, detailPaths } from "#lib/components/usage/paths.ts"
import { usable } from "#lib/state/node.svelte.ts"
import { need } from "#lib/state/cache.svelte.ts"
import { readSubject, readView } from "#lib/usage.ts"

// One app's (?app=), who's (?who=, with ?app= for an app's own work) or model's (?model=) use, in the view as it starts:
// the node puts these in the page, and a GET whose subject isn't in the address isn't asked. Another view (?period=…)
// is asked for here, and a change of view waits here for its numbers while the page shows the last ones.
export const _gets = [
	"/api/v1/people",
	"/api/v1/usage?months=13&by=app&app={app}",
	"/api/v1/usage?days=30&by=app,who,part,model,where&app={app}",
	"/api/v1/usage?days=30&by=day,who&app={app}",
	"/api/v1/usage?months=13&by=who,app&who={who}",
	"/api/v1/usage?days=30&by=app,who,part,model,where&who={who}",
	"/api/v1/usage?days=30&by=day,app&who={who}",
	"/api/v1/usage?months=13&by=who,app&app={app}&who={who}",
	"/api/v1/usage?days=30&by=app,who,part,model,where&app={app}&who={who}",
	"/api/v1/usage?days=30&by=day,app&app={app}&who={who}",
	"/api/v1/usage?months=13&by=model,where&model={model}",
	"/api/v1/usage?days=30&by=app,who,part,model,where&model={model}",
	"/api/v1/usage?days=30&by=day,app&model={model}",
]

export async function load({ url }: { url: URL }) {
	if (!usable()) return {}
	await need(...all(detailPaths(readSubject(url.searchParams), readView(url.searchParams))))
	return {}
}
