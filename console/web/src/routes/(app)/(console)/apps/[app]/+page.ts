import { loadGets } from "#lib/routes.ts"

// Its figures and rows come with the page: the people who have it, its keys, its use today and its icon.
export const _gets = [
	"/api/v1/workloads/status",
	"/api/v1/jobs",
	"/api/v1/people",
	"/api/v1/keys",
	"/api/v1/usage?by=app",
	"/_patai/api/me",
]
export const load = loadGets(_gets)
