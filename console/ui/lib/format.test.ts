import assert from "node:assert/strict"
import { test } from "node:test"

import { sentence } from "./format.ts"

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
