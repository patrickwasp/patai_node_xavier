// The one thing to say of a node's releases (the Updates page's first row): what's happening, what waits for the owner,
// or that there's nothing to do.
import type { Updates } from "./types.ts"

export type ReleaseState =
	/** On its way in. */
	| { kind: "installing"; version: string | null; percent: number; step: string }
	/** Installed, and starts at the next restart. */
	| { kind: "waiting"; version: string }
	/** Ready to install. `tried`: the node installed it before and went back from it. */
	| { kind: "offered"; version: string; tried: boolean }
	| { kind: "failed"; detail: string }
	| { kind: "unchecked" }
	/** No channel to look at. patai-update records that as a failed check each time its timer runs; it isn't one. */
	| { kind: "no-channel" }
	| { kind: "current" }

type Input = Pick<Updates, "channel" | "slots" | "check" | "tried" | "busy" | "installing" | "percent" | "step" | "history">

export function releaseState(updates: Input, release: string): ReleaseState {
	const { check } = updates
	if (updates.installing) {
		const step = updates.step.replace(/\.+$/, "")
		return { kind: "installing", version: updates.history[0]?.version || null, percent: updates.percent, step }
	}
	const waiting = updates.slots.find((slot) => slot.primary && !slot.booted)
	if (waiting && !updates.busy) return { kind: "waiting", version: waiting.version }
	if (!updates.channel) return { kind: "no-channel" }
	if (!check) return { kind: "unchecked" }
	if (check.offered && check.offered !== release) {
		return { kind: "offered", version: check.offered, tried: check.offered === updates.tried }
	}
	if (check.ok === false) return { kind: "failed", detail: check.detail ?? "" }
	return { kind: "current" }
}

/** The release a restart could go back to, in the other copy. null when there's none. */
export function previousRelease(updates: Pick<Updates, "slots">): string | null {
	const other = updates.slots.find((slot) => !slot.booted)
	if (!other || other.primary || other.state === "bad") return null
	return other.version || "The one it was set up with"
}
