// A static SPA (adapter-static): patai-api serves index.html for every page, with its first data in it.
import { IDENTITY } from "#lib/state/node.svelte.ts"
import { need } from "#lib/state/cache.svelte.ts"

export const ssr = false
export const prerender = false
export const trailingSlash = "always"

export async function load() {
	await need(IDENTITY)
	return {}
}
