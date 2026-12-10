import assert from "node:assert/strict"
import { test } from "node:test"

import { afterCodes, afterSignIn, asksForCode, type SignedIn } from "./sign-in-steps.ts"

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

test("someone owners require two-step of sets it up after any password, then goes on", () => {
  assert.equal(afterSignIn({ person: owner, must_change_password: false, two_step_setup: true }), "setup")
  assert.equal(afterSignIn({ person: owner, must_change_password: true, two_step_setup: true }), "choose")
  const result: SignedIn = { person: owner, must_change_password: false, two_step_setup: true, recovery_codes: codes }
  assert.equal(afterSignIn(result), "codes")
  assert.equal(afterCodes(result), "setup")
})

test("a password answered with a ticket asks for the code", () => {
  assert.equal(asksForCode({ second_step: "code", ticket: "t", wrong_codes: 2 }), true)
  assert.equal(asksForCode({ person: owner, must_change_password: false }), false)
})
