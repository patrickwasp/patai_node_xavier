import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/status", "/api/v1/resources", "/api/v1/domain", "/api/v1/usage?by=app"]
export const load = loadGets(_gets)
