// The one thing to say of a node's releases (the Updates page's first row): what's happening, what waits for the owner,
// or that there's nothing to do.
import type { Rollback } from "./report.ts"
import type { UpdateInstall, Updates } from "./types.ts"

export type ReleaseState =
	/** On its way in. */
	| { kind: "installing"; version: string | null; percent: number; step: string }
	/** Installed, and starts at the next restart. `other`: the channel has a different one, which would take its place.
	 * `failed`: what went wrong the last time, an install or a look at the channel. */
	| { kind: "waiting"; version: string; other: string | null; failed: string | null }
	/** Ready to install. `tried`: the node installed it before and went back from it. */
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
	const wrong = updates.channel && check?.ok === false ? (check.detail ?? "") : null
	const waiting = updates.slots.find((slot) => slot.primary && !slot.booted)
	if (waiting) {
		const other = offered === waiting.version ? null : offered
		return { kind: "waiting", version: waiting.version, other, failed: wrong }
	}
	if (!updates.channel) return { kind: "no-channel" }
	if (!check) return { kind: "unchecked" }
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

/** The release it last installed and went back from, with why: until it installs another, or that one again. */
export function wentBackFrom(updates: Pick<Updates, "tried" | "history">, release: string, rollbacks: Rollback[]): Rollback | null {
	const { tried, history } = updates
	if (!tried || tried === release) return null
	const back = rollbacks.find((rollback) => rollback.version === tried)
	const installed = history.find((install) => install.version === tried && install.state === "ok")
	return back && !(installed && back.time !== null && installed.time > back.time) ? back : null
}

/** An install, and why the node went back from it, if it did. */
export type Installed = UpdateInstall & { order: number; back: string | null }

/** Every install, newest first, each rollback on the one it undid: the newest install of that release before it. */
export function installs(history: UpdateInstall[], rollbacks: Rollback[]): Installed[] {
	const rows: Installed[] = history.map((install, order) => ({ ...install, order, back: null }))
	for (const { version, time, reason } of rollbacks) {
		const undone = rows.find((row) => row.version === version && row.state === "ok" && time !== null && row.time <= time)
		if (undone) undone.back ??= reason ?? "No reason was recorded"
	}
	return rows
}
