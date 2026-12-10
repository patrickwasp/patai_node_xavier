import assert from "node:assert/strict"
import { test } from "node:test"

import { removeWords } from "./components/apps/outside/outside.ts"

test("removing a service names it, and says its key goes when it has one", () => {
	assert.deepEqual(removeWords({ title: "OpenRouter", has_key: true }), { title: "Remove OpenRouter?", text: "Its key goes with it." })
	assert.deepEqual(removeWords({ title: "LAN models", has_key: false }), { title: "Remove LAN models?", text: null })
})
