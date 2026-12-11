// Which GETs each page shows first. A page says so in its +page.ts (`export const _gets = [...]`), and its load waits
// for them, from memory when it has them. scripts/routes.mjs reads the same lists into the build's routes.json, from
// which patai-api puts their answers in the page itself (internal/api/ui.go), so a page's first paint is whole.
import { need } from "./state/cache.svelte.ts"
import { usable } from "./state/node.svelte.ts"

/** A page's load: its GETs, filled from its query and its path's [name]s, waited for. */
export function loadGets(gets: string[]) {
	return async ({ url, params }: { url: URL; params?: Record<string, string> }) => {
		if (usable()) await need(...fillAll(gets, withParams(url.searchParams, params)))
		return {}
	}
}

/** A page's query with its path's [name]s in it, such as /apps/[app]/'s app, which win over the query's own, as
 * patai-api fills them (internal/api/ui.go). */
export function withParams(query: URLSearchParams, params?: Record<string, string>): URLSearchParams {
	if (!params || Object.keys(params).length === 0) return query
	const out = new URLSearchParams(query)
	for (const [name, value] of Object.entries(params)) out.set(name, value)
	return out
}

export function fillAll(gets: string[], query: URLSearchParams): string[] {
	return gets.map((get) => fill(get, query)).filter((get): get is string => get !== null)
}

/** {name} becomes the page's ?name=; a GET that needs one the page hasn't got isn't asked. {name?} may be empty. */
export function fill(get: string, query: URLSearchParams): string | null {
	let missing = false
	const out = get.replace(/\{([a-z_]+)(\??)\}/g, (_, name: string, optional: string) => {
		const value = query.get(name) ?? ""
		if (!value && !optional) missing = true
		return queryEscape(value)
	})
	return missing ? null : out
}

/** As Go's url.QueryEscape, so a page's GETs are the same paths the node put its answers under. */
export function queryEscape(value: string): string {
	return encodeURIComponent(value)
		.replace(/[!'()*]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase())
		.replace(/%20/g, "+")
}
