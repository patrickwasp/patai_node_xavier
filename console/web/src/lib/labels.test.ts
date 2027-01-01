import assert from "node:assert/strict"
import { existsSync, readdirSync, readFileSync } from "node:fs"
import { test } from "node:test"

import { actorLabel, auditAction, auditRefused, auditTarget } from "./labels.ts"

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

test("an app is named", () => {
  assert.equal(actorLabel("app:chat"), "Chat")
})

test("only what was refused or failed says so", () => {
  for (const result of ["ok", "queued", "started", "restarting", "set", "removed"]) assert.equal(auditRefused({ action: "model-add", result }), false)
  // A change of settings has them as its result.
  assert.equal(auditRefused({ action: "service-settings", result: '{"context":65536}' }), false)
  for (const result of ["refused", "wrong code", "unknown token"]) assert.equal(auditRefused({ action: "sign-in", result }), true)
})

test("what an account entry is about, in words", () => {
  const about = (action: string, target: string, kind: "account" | "node" = "account") => auditTarget({ kind, action, target })
  assert.equal(about("sign-in", "password and code"), "Password and code")
  assert.equal(about("sign-out", "self"), "")
  assert.equal(about("sign-out", "by an owner"), "By an owner")
  assert.equal(about("person-add", "member"), "Member")
  assert.equal(about("person-apps", "chat,ai-api"), "Chat, AI API")
  assert.equal(about("key-use", "key"), "API key")
  assert.equal(about("update-upload", "2026.12.08-1", "node"), "2026.12.08-1")
})

// The node's code says what it writes in the trail. Not in an image's build, which has only console/web.
const API = new URL("../../../internal/api/", import.meta.url)
test("every action the node records has words", { skip: !existsSync(API) }, () => {
  const writes = [/audit\(r, [^,]+, "([a-z-]+)"/g, /(?:startJob|queueJob|outsideChange|ownerEntry)\((?:w, )?r, p, "([a-z-]+)"/g, /diskAnswer\("([a-z-]+)"/g, /\bAction: +"([a-z-]+)"/g, /\ba\.Action(?:, [a-zA-Z., ]+)? = (?:[^"\n]*, )?"([a-z-]+)"/g]
  const actions = new Set<string>()
  for (const file of readdirSync(API).filter((name) => name.endsWith(".go") && !name.endsWith("_test.go"))) {
    const source = readFileSync(new URL(file, API), "utf8")
    for (const pattern of writes) for (const [, action] of source.matchAll(pattern)) actions.add(action)
  }
  assert.ok(actions.size > 40, `found only ${actions.size}`)
  assert.deepEqual([...actions].filter((action) => auditAction(action, false) === action && auditAction(action, true) === action), [])
})
