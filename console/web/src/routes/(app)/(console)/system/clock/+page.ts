import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/clock", "/api/v1/zone"]
export const load = loadGets(_gets)
