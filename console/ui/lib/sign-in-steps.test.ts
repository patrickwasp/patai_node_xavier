import assert from "node:assert/strict"
import { test } from "node:test"

import { afterCodes, afterSignIn, type SignedIn } from "./sign-in-steps.ts"

const codes = Array.from({ length: 8 }, (_, i) => `CODE${i}-AAAAA-BBBBB-CCCCC`)
const owner = { name: "Ben", role: "owner" }

test("an owner added with a password sees their codes, then chooses a password", () => {
  const result: SignedIn = { person: owner, must_change_password: true, recovery_codes: codes }
  assert.equal(afterSignIn(result), "codes")
  assert.equal(afterCodes(result), "choose")
})

test("an owner with their own password sees their codes, then goes on", () => {
  const result: SignedIn = { person: owner, must_change_password: false, recovery_codes: codes }
  assert.equal(afterSignIn(result), "codes")
  assert.equal(afterCodes(result), "leave")
})

test("the first owner, whose codes came at claim, goes on", () => {
  assert.equal(afterSignIn({ person: owner, must_change_password: false }), "leave")
})

test("a member given a password chooses one", () => {
  assert.equal(afterSignIn({ person: { name: "Ana", role: "member" }, must_change_password: true }), "choose")
})

test("no codes is the same as none", () => {
  assert.equal(afterSignIn({ person: owner, must_change_password: true, recovery_codes: [] }), "choose")
})
