// What to say of a node's last look for new releases. A node with no update channel doesn't look, and that isn't a
// failure, though patai-update records "no update channel is set" as one each time its timer runs: it's shown as plainly
// as there being no channel.

export type CheckShown =
	| { kind: "no-channel" }
	| { kind: "unchecked" }
	| { kind: "failed"; detail: string }
	| { kind: "ok"; detail: string }

export function checkShown(
	channel: string | null | undefined,
	check: { ok: boolean | null; detail: string | null } | null | undefined,
): CheckShown {
	if (!channel) return { kind: "no-channel" }
	if (!check) return { kind: "unchecked" }
	if (check.ok === false) return { kind: "failed", detail: check.detail ?? "" }
	return { kind: "ok", detail: check.detail ?? "" }
}
