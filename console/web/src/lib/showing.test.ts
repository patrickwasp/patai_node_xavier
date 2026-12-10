import assert from "node:assert/strict"
import { test } from "node:test"

import { showing } from "./showing.ts"

test("a list that failed to load says so, with no spinner under the error", () => {
	assert.equal(showing({ data: undefined, error: "The node didn't answer." }), "failed")
	assert.equal(showing({ data: undefined, error: null }), "loading")
	assert.equal(showing({ data: [], error: null }), "data")
	// What came before stays shown when asking again fails; the error shows above it.
	assert.equal(showing({ data: [{ id: 1 }], error: "The node didn't answer." }), "data")
})
