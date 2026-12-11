import assert from "node:assert/strict"
import { test } from "node:test"

import { checkShown } from "./updates.ts"

test("a node with no channel says so, not that its check failed", () => {
	const failed = { ok: false, detail: "no update channel is set" }
	assert.deepEqual(checkShown("", failed), { kind: "no-channel" })
	assert.deepEqual(checkShown(null, failed), { kind: "no-channel" })
	assert.deepEqual(checkShown(undefined, null), { kind: "no-channel" })
})

test("with a channel, a check that failed still says so", () => {
	const channel = "http://files.example.lan/patai"
	assert.deepEqual(checkShown(channel, { ok: false, detail: "the channel didn't answer" }), {
		kind: "failed",
		detail: "the channel didn't answer",
	})
	assert.deepEqual(checkShown(channel, { ok: false, detail: null }), { kind: "failed", detail: "" })
	assert.deepEqual(checkShown(channel, { ok: true, detail: "up to date" }), { kind: "ok", detail: "up to date" })
	assert.deepEqual(checkShown(channel, null), { kind: "unchecked" })
})
