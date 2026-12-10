import { loadGets } from "#lib/routes.ts"

// Every tab's first data comes with the page, so a tab shows whole as soon as it's chosen: the keys and the newest
// requests are small.
export const _gets = [
	"/api/v1/workloads/status",
	"/api/v1/jobs",
	"/api/v1/keys",
	"/api/v1/api-requests?app={name}&limit=50",
]
export const load = loadGets(_gets)
