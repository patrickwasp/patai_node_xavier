import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/updates", "/api/v1/status"]
export const load = loadGets(_gets)
