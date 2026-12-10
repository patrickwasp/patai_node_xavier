import { loadGets } from "#lib/routes.ts"

export const _gets = ["/api/v1/tokens", "/api/v1/ssh-keys"]
export const load = loadGets(_gets)
