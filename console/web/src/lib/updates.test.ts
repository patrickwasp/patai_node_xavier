import assert from "node:assert/strict"
import { test } from "node:test"

import { installs, previousRelease, releaseState, wentBackFrom } from "./updates.ts"

const RUNNING = "2026.12.06-1"
const slot = (version: string, booted: boolean, primary: boolean, state = "normal") => ({ name: "", state, version, booted, primary })
const settled = {
	channel: "http://files.example.lan/patai",
	slots: [slot(RUNNING, true, true), slot("2026.12.05-1", false, false)],
	check: { time: "", ok: true, detail: "up to date" },
	tried: "", installing: false, percent: 0, step: "", history: [],
}
const state = (over: object) => releaseState({ ...settled, ...over }, RUNNING)
const offered = { time: "", ok: true, detail: "", offered: "2026.12.08-1" }

test("nothing to do: up to date, not looked yet, or no channel", () => {
	assert.deepEqual(state({}), { kind: "current" })
	assert.deepEqual(state({ check: { ...offered, offered: RUNNING } }), { kind: "current" })
	assert.deepEqual(state({ check: null }), { kind: "unchecked" })
	assert.deepEqual(state({ channel: "", check: { time: "", ok: false, detail: "no update channel is set" } }), { kind: "no-channel" })
	assert.deepEqual(state({ check: { time: "", ok: false, detail: "no route" } }), { kind: "failed", detail: "no route", worked: null })
})

test("a release ready to install, and one the node went back from", () => {
	assert.deepEqual(state({ check: offered }), { kind: "offered", version: "2026.12.08-1", tried: false, failed: null })
	assert.deepEqual(state({ check: offered, tried: "2026.12.08-1" }), { kind: "offered", version: "2026.12.08-1", tried: true, failed: null })
	const broke = { ...offered, ok: false, detail: "installing 2026.12.08-1 failed" }
	assert.deepEqual(state({ check: broke }), { kind: "offered", version: "2026.12.08-1", tried: false, failed: "installing 2026.12.08-1 failed" })
})

test("an install under way, then waiting for a restart, whatever the channel says", () => {
	const installing = { installing: true, percent: 40, step: "Copying image...", history: [{ time: "", version: "2026.12.08-1", source: "", state: "running", detail: "" }] }
	assert.deepEqual(state({ ...installing, check: offered }), { kind: "installing", version: "2026.12.08-1", percent: 40, step: "Copying image" })
	const slots = [slot(RUNNING, true, false), slot("2026.12.08-1", false, true)]
	// The node notes a release as tried when it installs it, so one waiting isn't one it went back from.
	const waiting = { kind: "waiting", version: "2026.12.08-1", other: null, failed: null }
	assert.deepEqual(state({ slots, check: offered, tried: "2026.12.08-1" }), waiting)
	assert.deepEqual(state({ slots, channel: "" }), waiting)
	assert.deepEqual(state({ slots, check: { ...offered, offered: "2026.12.09-1" } }), { ...waiting, other: "2026.12.09-1" })
	assert.deepEqual(state({ slots, check: { time: "", ok: false, detail: "no route" } }), { ...waiting, failed: "no route" })
})

test("the release before is the other copy's, unless it can't start or is next", () => {
	assert.equal(previousRelease(settled), "2026.12.05-1")
	assert.equal(previousRelease({ slots: [slot(RUNNING, true, true), slot("", false, false)] }), "The one it was set up with")
	assert.equal(previousRelease({ slots: [slot(RUNNING, true, true), slot("2026.12.05-1", false, false, "bad")] }), null)
	assert.equal(previousRelease({ slots: [slot(RUNNING, true, false), slot("2026.12.08-1", false, true)] }), null)
})

test("a release it went back from is news until another is installed", () => {
	const back = { version: "2026.12.08-1", time: "2026-12-08T10:00:00Z", reason: "failed units: a.service" }
	const at = (tried: string, installed?: string, rollbacks = [back]) => {
		const history = installed ? [{ version: tried, time: installed, state: "ok", source: "file", detail: "" }] : []
		return wentBackFrom({ tried, history }, RUNNING, rollbacks)
	}
	assert.equal(at("2026.12.08-1"), back)
	assert.equal(at("2026.12.08-1", "2026-12-08T09:00:00Z"), back)
	// Installed again since, and waiting for a restart.
	assert.equal(at("2026.12.08-1", "2026-12-09T09:00:00Z"), null)
	assert.equal(at("2026.12.08-1", undefined, []), null)
	assert.equal(at(RUNNING), null)
	assert.equal(at(""), null)
})

test("history says which install it went back from, and why", () => {
	const install = (version: string, time: string, state = "ok") => ({ version, time, state, source: "file", detail: "" })
	const history = [install("2", "2026-12-09"), install("2", "2026-12-07"), install("1", "2026-12-06"), install("2", "2026-12-05", "failed")]
	const rows = installs(history, [{ version: "2", time: "2026-12-08", reason: "failed units: a.service" }, { version: "0", time: "2026-12-01", reason: null }])
	assert.deepEqual(rows.map((row) => row.back), [null, "failed units: a.service", null, null])
	assert.deepEqual(rows.map((row) => row.order), [0, 1, 2, 3])
})
