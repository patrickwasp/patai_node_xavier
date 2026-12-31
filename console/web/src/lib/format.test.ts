import assert from "node:assert/strict"
import { test } from "node:test"

import { sentence, when } from "./format.ts"

test("a lower-case message becomes a sentence", () => {
  assert.equal(sentence("whole, and it opens with the key"), "Whole, and it opens with the key.")
})

test("a sentence stays as it is", () => {
  assert.equal(sentence("That's this node's key."), "That's this node's key.")
  assert.equal(sentence("is it there?"), "Is it there?")
})

test("nothing stays nothing", () => {
  assert.equal(sentence(""), "")
  assert.equal(sentence("  "), "")
})

test("a date has its year only when it isn't this one", () => {
  const now = new Date(2026, 11, 31)
  assert.doesNotMatch(when(new Date(2026, 0, 2, 9, 5).toISOString(), { now }) ?? "", /2026/)
  assert.match(when(new Date(2025, 0, 2, 9, 5).toISOString(), { now }) ?? "", /2025/)
  assert.match(when(new Date(2026, 0, 2, 9, 5, 7).toISOString(), { now, seconds: true }) ?? "", /07/)
  assert.equal(when(null), null)
  assert.equal(when("soon"), "soon")
})
