import { AUDIT_FIRST, needFresh } from "#lib/components/logs/logs.ts"

// The newest 50 entries (AUDIT_FIRST); Load older asks for the next 50.
export const _gets = ["/api/v1/audit?limit=50"]

export async function load() {
	await needFresh(AUDIT_FIRST)
	return {}
}
