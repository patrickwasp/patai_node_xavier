import { loadGets } from "#lib/routes.ts"

export const _gets = [
	"/api/v1/network",
	"/api/v1/power-mode",
	"/api/v1/clock",
	"/api/v1/zone",
	"/api/v1/certificate",
	"/api/v1/tailscale",
	"/api/v1/domain",
	"/api/v1/disk",
	"/api/v1/status",
]
export const load = loadGets(_gets)
