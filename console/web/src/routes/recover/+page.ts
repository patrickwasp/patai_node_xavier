// A recovery code is used on the node's sign-in page (+page.svelte goes there). Nothing to show first.
import { loadGets } from "#lib/routes.ts"

export const _gets: string[] = []
export const load = loadGets(_gets)
