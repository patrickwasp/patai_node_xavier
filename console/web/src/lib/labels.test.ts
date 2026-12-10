import assert from "node:assert/strict"
import { test } from "node:test"

import { actorLabel } from "./labels.ts"

test("a person is named from People", () => {
  assert.equal(actorLabel("person:4f2a", "Ada"), "Ada")
})

test("the node's own work is the node's", () => {
  assert.equal(actorLabel("schedule"), "The node")
  assert.equal(actorLabel("node"), "The node")
})

test("a token is named as one", () => {
  assert.equal(actorLabel("token:ci"), "Token ci")
})

test("an id with no name is nobody named", () => {
  assert.equal(actorLabel("person:4f2a"), "Someone")
})
