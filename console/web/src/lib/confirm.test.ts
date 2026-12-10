import assert from "node:assert/strict"
import { test } from "node:test"

import { ask, closed, dismiss, failed } from "./confirm.ts"

test("opening it again for another starts with no error from the last one", () => {
	let c = failed(ask({ id: 1, name: "a.example" }), "Not possible now.")
	c = dismiss(c)
	c = ask({ id: 2, name: "b.example" })
	assert.deepEqual(c, { open: true, about: { id: 2, name: "b.example" }, error: null })
})

test("closing keeps what it was about, so the fading dialog keeps its words", () => {
	const c = dismiss(ask({ id: 1, name: "a.example" }))
	assert.equal(c.open, false)
	assert.deepEqual(c.about, { id: 1, name: "a.example" })
})

test("a failure stays in it while it's open", () => {
	const c = failed(ask("x"), "Not possible now.")
	assert.equal(c.open, true)
	assert.equal(c.error, "Not possible now.")
	assert.deepEqual(closed, { open: false, about: null, error: null })
})
