import { loadGets } from "#lib/routes.ts"

// The list of backups isn't here: it's read from where they go, which can take a minute.
export const _gets = ["/api/v1/backups"]
export const load = loadGets(_gets)
