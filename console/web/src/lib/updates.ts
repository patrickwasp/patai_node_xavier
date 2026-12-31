// The one thing to say of a node's releases (the Updates page's first row): what's happening, what waits for the owner,
// or that there's nothing to do.
import type { Updates } from "./types.ts"

export type ReleaseState =
	/** On its way in. */
	| { kind: "installing"; version: string | null; percent: number; step: string }
	/** Installed, and starts at the next restart. `newer`: the channel has a later one, which would take its place. */
	| { kind: "waiting"; version: string; newer: string | null }
	/** Ready to install. `tried`: the node installed it before and went back from it. `failed`: what went wrong the last
	 * time, an install or a look at the channel. */
	| { kind: "offered"; version: string; tried: boolean; failed: string | null }
	/** The channel couldn't be read. `worked`: when it last could. */
	| { kind: "failed"; detail: string; worked: string | null }
	| { kind: "unchecked" }
	/** No channel to look at. patai-update records that as a failed check each time its timer runs; it isn't one. */
	| { kind: "no-channel" }
	| { kind: "current" }

export type ReleaseInput = Pick<Updates, "channel" | "slots" | "check" | "tried" | "installing" | "percent" | "step" | "history">

export function releaseState(updates: ReleaseInput, release: string): ReleaseState {
	const { check } = updates
	if (updates.installing) {
		const step = updates.step.replace(/\.+$/, "")
		return { kind: "installing", version: updates.history[0]?.version || null, percent: updates.percent, step }
	}
	const offered = updates.channel && check?.offered && check.offered !== release ? check.offered : null
	const waiting = updates.slots.find((slot) => slot.primary && !slot.booted)
	if (waiting) return { kind: "waiting", version: waiting.version, newer: offered === waiting.version ? null : offered }
	if (!updates.channel) return { kind: "no-channel" }
	if (!check) return { kind: "unchecked" }
	const wrong = check.ok === false ? (check.detail ?? "") : null
	if (offered) return { kind: "offered", version: offered, tried: offered === updates.tried, failed: wrong }
	if (wrong !== null) return { kind: "failed", detail: wrong, worked: check.last_success ?? null }
	return { kind: "current" }
}

/** The release a restart could go back to, in the other copy. null when there's none. */
export function previousRelease(updates: Pick<Updates, "slots">): string | null {
	const other = updates.slots.find((slot) => !slot.booted)
	if (!other || other.primary || other.state === "bad") return null
	return other.version || "The one it was set up with"
}
