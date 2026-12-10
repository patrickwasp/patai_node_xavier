// The sign-in page is held off while the node is meant to be away: a restart, a restore, a factory reset, a network
// change. A 401 then goes to whoever asked, and nothing leaves the page; once nothing holds it, a 401 signs in again.
import assert from "node:assert/strict"
import { test } from "node:test"

const went: string[] = []
Object.assign(globalThis, {
	window: { location: { pathname: "/system/", search: "", assign: (url: string) => went.push(url), reload: () => {} } },
})
const { api, ApiError, holdSignIn, leaveForSignIn } = await import("./state/api.ts")

const refuse = (code: string, status = 401) => {
	globalThis.fetch = async () => new Response(JSON.stringify({ code, error: "no" }), { status })
}

test("signed out, a page leaves for the sign-in page, coming back to itself", async () => {
	went.length = 0
	refuse("login")
	void api("/api/v1/jobs")
	await new Promise((resolve) => setTimeout(resolve, 10))
	assert.deepEqual(went, ["/_patai/sign-in/?next=%2Fsystem%2F"])
})

test("held, a 401 goes to the caller and the page stays", async () => {
	went.length = 0
	refuse("login")
	const release = holdSignIn()
	await assert.rejects(api("/api/v1/jobs"), (e: unknown) => e instanceof ApiError && e.code === "login")
	void leaveForSignIn()
	assert.deepEqual(went, [])
	release()
	release() // twice is harmless
	void leaveForSignIn()
	assert.deepEqual(went, ["/_patai/sign-in/?next=%2Fsystem%2F"])
})

test("two holds: the page stays until both let go", async () => {
	went.length = 0
	const a = holdSignIn()
	const b = holdSignIn()
	a()
	void leaveForSignIn()
	assert.deepEqual(went, [])
	b()
	void leaveForSignIn()
	assert.equal(went.length, 1)
})

test("an anonymous ask hears its 401 and never leaves", async () => {
	went.length = 0
	refuse("login")
	await assert.rejects(api("/_patai/api/me", { anonymous: true }), (e: unknown) => e instanceof ApiError && e.status === 401)
	assert.deepEqual(went, [])
})
