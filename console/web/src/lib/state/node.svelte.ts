// Who the node is and who's signed in, as every page reads them: from the page's first data, kept fresh by the cache.
import type { Identity, Session } from "../types.ts"
import { resource } from "./cache.svelte.ts"

export const IDENTITY = "/api/identity"
export const SESSION = "/api/v1/session"

/** The node's name, release and state. */
export const identity = () => resource<Identity>(IDENTITY)

/** Whether the node is claimed and running normally: the only state in which its pages ask it anything. In recovery,
 * or before a claim, they show what the node said in its page instead. */
export const usable = () => identity().data?.state === "claimed"

/** Whether this kind of node has a piece of hardware not every one does, such as power-mode. */
export const has = (hardware: string) => identity().data?.hardware?.includes(hardware) ?? false

/** The person signed in. */
export const session = () => resource<Session>(SESSION)

/** An owner: the console is theirs, read and run with their session. Only an action that can't be undone asks for the
 * password again (patai_docs design/node-ui/plan.md, The password, for dangerous actions only). */
export const isOwner = (s: Session | undefined) => s?.role === "owner"

/** A tab's title: the page, then the node's name. The grid is the name alone. */
export function title(page?: string): string {
	const name = identity().data?.name ?? "patai"
	return page ? `${page} · ${name}` : name
}
