import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/status", "/api/v1/resources", "/api/v1/network"]
export const load = loadGets(_gets)
