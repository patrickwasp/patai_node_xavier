import { loadGets } from "#lib/routes.ts"

// The newest requests come with the page (RequestLog asks for the same path); older ones when asked.
export const _gets = ["/api/v1/workloads/status", "/api/v1/api-requests?app={app}&limit=50"]
export const load = loadGets(_gets)
