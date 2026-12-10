import assert from "node:assert/strict"
import { test } from "node:test"

import { bootLabel } from "./boots.ts"

test("a start's label: which, and when it ran", () => {
	assert.equal(bootLabel({ id: "a", index: 0 }), "This start")
	const before = bootLabel({ id: "b", index: -1, first: "2026-12-08T09:00:00Z", last: "2026-12-08T17:30:00Z" })
	assert.ok(before.startsWith("The start before · "), before)
	assert.ok(before.includes(" to "), before)
	assert.ok(bootLabel({ id: "c", index: -3 }).startsWith("3 starts ago"))
})

test("a bad or missing date is left out, never a failure", () => {
	assert.equal(bootLabel({ id: "b", index: -1, first: "2026-12-08T09:00:00Z", last: "not a date" }).includes(" to "), false)
	assert.ok(bootLabel({ id: "b", index: -1, first: "2026-12-08T09:00:00Z", last: "not a date" }).startsWith("The start before · from "))
	assert.equal(bootLabel({ id: "b", index: -1, first: "nope", last: "2026-12-08T17:30:00Z" }), "The start before")
	assert.equal(bootLabel({ id: "b", index: -2, last: "2026-12-08T17:30:00Z" }), "2 starts ago")
})
