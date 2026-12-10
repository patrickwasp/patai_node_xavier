// Everything past the sign-in: the person signed in, and an owner's bar: the count and the network banner. On a page
// change the page shown stays until its first GETs are in (lib/routes.ts), from memory when they are.
import { need } from "#lib/state/cache.svelte.ts"
import { isOwner, session, usable } from "#lib/state/node.svelte.ts"

export const _gets = ["/api/v1/session"]
export const _ownerGets = ["/api/v1/status", "/api/v1/updates", "/api/v1/backups", "/api/v1/network"]

export async function load() {
	if (!usable()) return {}
	await need(..._gets)
	if (isOwner(session().data)) await need(..._ownerGets)
	return {}
}
