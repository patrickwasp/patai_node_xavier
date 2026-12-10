import { loadGets } from "#lib/routes.ts"

// You, your devices and activity, two-step sign-in, and your AI use in the last 30 days (components/usage/paths.ts).
export const _gets = [
	"/_patai/api/me",
	"/_patai/api/two-step",
	"/_patai/api/devices",
	"/_patai/api/activity",
	"/_patai/api/usage?days=30&by=app,model,where",
	"/_patai/api/usage?days=30&by=day",
]
export const load = loadGets(_gets)
