// The claim (docs/console.md): nothing it shows first is more than who the node is, which every page carries.
import { loadGets } from "#lib/routes.ts"

export const _gets: string[] = []
export const load = loadGets(_gets)
