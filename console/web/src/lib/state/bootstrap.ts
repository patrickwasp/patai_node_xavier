// The page's first data (console/internal/api/ui.go): who the node is, and the answers the page shows first, by the
// GET they answer. Read once, before anything renders, so the first paint is the whole page.
import type { Identity } from "../types.ts"

export type BootFailure = { status: number; code: string }

export type Boot = {
	identity: Identity
	data: Record<string, unknown>
	errors?: Record<string, BootFailure>
}

let boot: Boot | null | undefined

/** The page's first data, or null where the page came without it (pnpm dev). */
export function bootstrap(): Boot | null {
	if (boot !== undefined) return boot
	boot = null
	const script = typeof document === "undefined" ? null : document.getElementById("__CONSOLE_BOOTSTRAP__")
	if (script?.textContent) {
		try {
			boot = JSON.parse(script.textContent) as Boot
		} catch {
			boot = null
		}
	}
	return boot
}
