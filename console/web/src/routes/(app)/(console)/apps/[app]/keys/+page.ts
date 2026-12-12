import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/workloads/status", "/api/v1/keys"]
export const load = loadGets(_gets)
