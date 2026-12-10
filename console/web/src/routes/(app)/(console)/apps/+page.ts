import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/workloads/status", "/api/v1/jobs", "/api/v1/usage?by=app", "/api/v1/outside"]
export const load = loadGets(_gets)
