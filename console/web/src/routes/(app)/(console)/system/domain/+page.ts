import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/domain", "/api/v1/certificate"]
export const load = loadGets(_gets)
