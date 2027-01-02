import assert from "node:assert/strict"
import { test } from "node:test"

import {
	accountFor,
	appStatus,
	downloadSize,
	memorySplit,
	servicesOf,
	sharedWith,
	choicesOf,
	fetching,
	keysOf,
	limitWords,
	optionWords,
	partState,
	serviceTitle,
	settingOptions,
	shown,
} from "./apps.ts"
import type { APIKey, App, WorkloadFetch, WorkloadSetting, WorkloadStack, WorkloadStatus } from "./types.ts"

function stack(name: string, over: Partial<WorkloadStack> = {}): WorkloadStack {
	return {
		name,
		title: name.toUpperCase(),
		version: "1",
		services: [{ name, title: name, image: "x", state: "running", healthy: true, restarts: 0, memory: null, gpu_memory: null }],
		image: { name, size: 1000, here: true },
		models: [],
		one_model: false,
		formats: [],
		settings: [],
		secrets: [],
		...over,
	}
}

function app(over: Partial<App> = {}): App {
	return {
		name: "chat",
		title: "Chat",
		about: "",
		version: "1",
		apis: [],
		services: ["llm"],
		on: true,
		apis_on: [],
		running: ["llm"],
		...over,
	}
}

function status(stacks: WorkloadStack[], fetch: WorkloadFetch | null = null): WorkloadStatus {
	return { chosen: [], running: [], apps: [], disk: "ready", busy: false, fetch, stacks, memory: null }
}

const download: WorkloadFetch = { stack: "llm", step: "model", total: 10, done: 5, source: "x", detail: "", time: "" }

test("an app that's on and answering says On, and nothing more", () => {
	assert.deepEqual(appStatus(app(), status([stack("llm")])), { text: "On", level: "unknown" })
})

test("a download comes first, on or off, with how much has come", () => {
	const off = appStatus(app({ on: false }), status([stack("llm")], download))
	assert.equal(off.text, "Downloading · 5 B of 10 B")
	assert.equal(off.progress, 0.5)
	assert.equal(appStatus(app(), status([stack("llm")], { ...download, step: "checking" })).text, "Getting ready")
	assert.equal(fetching(download, ["other"]), null)
	assert.equal(fetching({ ...download, step: "failed" }, ["llm"]), null)
})

test("an app that's off says what it would download, or Off", () => {
	const missing = stack("llm", { image: { name: "llm", size: 4_000_000_000, here: false } })
	assert.deepEqual(appStatus(app({ on: false }), status([missing])), { text: "Not downloaded · 4.0 GB", level: "unknown" })
	assert.deepEqual(appStatus(app({ on: false }), status([stack("llm")])), { text: "Off", level: "unknown" })
	// A model it keeps but doesn't run isn't in the way: it's Off, and Turn on gets the model.
	const kept = stack("llm", { one_model: true, models: [
		{ name: "a", size: 10, here: true, in_use: true },
		{ name: "b", size: 20, here: false, kept: true },
	] })
	assert.deepEqual(appStatus(app({ on: false }), status([kept])), { text: "Off", level: "unknown" })
	assert.equal(downloadSize(app({ on: false }), status([kept])), 20)
	const notYet = stack("llm", { one_model: true, models: [{ name: "a", size: 10, here: false, in_use: true, kept: true }] })
	assert.equal(appStatus(app({ on: false }), status([notYet])).text, "Not downloaded · 10 B")
	// What it would run: its own services and its APIs that are on, not those that are off.
	const a = app({
		on: false,
		services: [],
		apis_on: ["chat"],
		apis: [
			{ name: "chat", title: "Chat", about: "", service: "llm", routes: [] },
			{ name: "images", title: "Images", about: "", service: "img", routes: [] },
		],
	})
	assert.deepEqual(servicesOf(a), ["llm"])
	assert.equal(downloadSize(a, status([stack("llm"), stack("img", { image: { name: "img", size: 9, here: false } })])), 0)
})

test("what needs the owner says so, and what for", () => {
	const failed = stack("llm", { data: { record: { state: "failed", error: "Its database didn't answer." } as never } })
	assert.deepEqual(appStatus(app(), status([failed])), {
		text: "Couldn't start",
		level: "warn",
		needs: "LLM couldn't start. Its database didn't answer.",
	})
	const broken = appStatus(app({ on: false }), status([stack("llm")], { ...download, step: "failed", detail: "the mirror said 404" }))
	assert.equal(broken.needs, "LLM couldn't download. The mirror said 404.")
	// A graphics card that's gone.
	const cardless = { ...status([stack("llm")]), memory: { budget: 1, services: {}, graphics: { budget: 0, services: { llm: 9 } } } }
	assert.equal(appStatus(app(), cardless).needs, "Chat needs an NVIDIA graphics card, and this node has none.")
	// Running but not answering: starting at first, the owner's after a few minutes.
	const now = Date.parse("2026-12-11T12:00:00Z")
	const quiet = (since: string) => stack("llm", { services: [{ ...stack("llm").services[0], healthy: false, started_at: since }] })
	assert.equal(appStatus(app(), status([quiet("2026-12-11T11:59:00Z")]), now).text, "Starting")
	assert.equal(appStatus(app(), status([quiet("2026-12-11T11:50:00Z")]), now).level, "warn")
	const down = stack("llm", { services: [{ ...stack("llm").services[0], state: "exited" }] })
	assert.equal(appStatus(app(), status([down])).text, "Starting")
})

test("a service is named as its app's API names it", () => {
	const a = app({ running: ["llm", "img"], apis: [{ name: "images", title: "Images", about: "", service: "img", routes: [] }] })
	assert.equal(serviceTitle(a, "img", [stack("img")]), "Images")
	assert.equal(serviceTitle(a, "llm", [stack("llm")]), "LLM")
	assert.equal(serviceTitle(a, "gone", []), "gone")
})

test("a part says how much of it is here", () => {
	assert.equal(partState({ name: "x", size: 2_000_000, here: false, partial: 1_000_000 }), "1.0 MB of 2.0 MB so far")
	assert.equal(partState({ name: "x", size: 2_000_000, here: false }), "2.0 MB to download")
})

test("an owner account is asked for until it's given or used", () => {
	const secrets = [
		{ name: "admin-email", title: "Email", set: false, once: true },
		{ name: "admin-password", title: "Password", set: false, once: true },
	]
	const info = status([stack("llm", { secrets })])
	assert.equal(accountFor(app(), info)?.name, "llm")
	const used = status([stack("llm", { secrets: secrets.map((s) => ({ ...s, used: true })) })])
	assert.equal(accountFor(app(), used), null)
})

test("a setting's value and choices are in words, up to the model's limit", () => {
	const setting: WorkloadSetting = { name: "ctx", title: "Context", type: "choice", choices: [4096, 8192, "auto"], default: null, unit: "tokens" }
	assert.equal(shown(setting, null), "Model's")
	assert.equal(shown(setting, "auto"), "Auto")
	assert.deepEqual(choicesOf(setting, 4096), [4096, "auto"])
})

test("a key's limits are in a line, or none", () => {
	assert.equal(limitWords({ apis: [], max_concurrent: 0, max_body: 0, tokens_per_day: 0, images_per_day: 0 }), "None")
	assert.equal(
		limitWords({ apis: [], max_concurrent: 2, max_body: 5_000_000, tokens_per_day: 0, images_per_day: 0 }),
		"2 at once · requests to 5.0 MB",
	)
})

test("a choice setting keeps the value it has, even over this model's limit, and says so", () => {
	const context: WorkloadSetting = { name: "ctx", title: "Context", type: "choice", choices: [4096, 8192, 16384, 32768], unit: "tokens", default: null }
	const values = (o: ReturnType<typeof settingOptions>) => o?.map((option) => option.value)
	// Set within the limit: the choices up to it.
	assert.deepEqual(values(settingOptions(context, 8192, 16384)), [4096, 8192, 16384])
	// Set over it, after a smaller model was chosen: kept, in its place, marked.
	const over = settingOptions(context, 32768, 16384)
	assert.deepEqual(values(over), [4096, 8192, 16384, 32768])
	assert.equal(optionWords(context, over![3]), "32,768 tokens (over this model's limit)")
	assert.equal(optionWords(context, over![1]), "8,192 tokens")
	// A value that isn't one of its choices, under the limit: kept too, unmarked.
	assert.deepEqual(values(settingOptions(context, 6000, 16384)), [4096, 6000, 8192, 16384])
	// Nothing set: the model's own first.
	assert.deepEqual(values(settingOptions(context, null, 16384)), [null, 4096, 8192, 16384])
	// Not a choice setting.
	assert.equal(settingOptions({ ...context, type: "int", choices: undefined }, 5, 10), null)
})

test("an app's memory is its own and what it shares with another app that's on", () => {
	const info = { ...status([stack("llm"), stack("web")]), memory: { budget: 28000, services: { llm: 16000, web: 100 } } }
	const chat = app({ running: ["llm", "web"] })
	const api = app({ name: "ai-api", title: "AI API", running: ["llm"] })
	info.apps = [chat, api]
	assert.deepEqual(sharedWith(chat, "llm", info), ["AI API"])
	assert.deepEqual(memorySplit(chat, info), { own: 100 * 2 ** 20, shared: 16000 * 2 ** 20, reserved: [] })
	assert.equal(memorySplit(app({ on: false }), info), null)
	// A graphics card with memory of its own holds the models there.
	const pc = { ...info, memory: { ...info.memory, graphics: { budget: 24000, services: { llm: 19000 } } } }
	assert.equal(memorySplit(chat, pc)?.graphics, 19000 * 2 ** 20)
})

test("an app's memory names the room reserved for its computer, running or not, counted once", () => {
	const memory = { budget: 27136, services: { llm: 16000, terminal: 512 }, reserved: { terminal: 512 } }
	const info = { ...status([stack("llm")]), memory }
	const apis = [{ name: "chat", title: "Chat", service: "llm" }, { name: "terminal", title: "Computer", service: "terminal", person: true }] as App["apis"]
	const chat = app({ running: ["llm"], apis })
	info.apps = [chat]
	assert.deepEqual(memorySplit(chat, info), { own: 16000 * 2 ** 20, shared: 0, reserved: [["terminal", 512 * 2 ** 20]] })
	// A computer that runs is still the reservation, not its own again.
	assert.deepEqual(memorySplit(app({ running: ["llm", "terminal"], apis }), info)?.own, 16000 * 2 ** 20)
	// Not another app's.
	assert.deepEqual(memorySplit(app({ name: "ai-api", running: ["llm"] }), info)?.reserved, [])
})

test("an app's Keys are those that reach its APIs", () => {
	const limits = { max_concurrent: 0, max_body: 0, tokens_per_day: 0, images_per_day: 0 }
	const key = (id: number, apis: string[]): APIKey =>
		({ id, name: `k${id}`, scope: "key", created_by: "ada", created_at: "", expires_at: null, last_used_at: null, limits: { apis, ...limits }, today: null }) as unknown as APIKey
	const aiApi = app({ name: "ai-api", apis: [{ name: "chat", title: "Chat" }, { name: "images", title: "Images" }] as App["apis"] })
	const keys = [key(1, []), key(2, ["chat"]), key(3, ["search"]), key(4, ["images", "search"])]
	assert.deepEqual(keysOf(aiApi, keys).map((k) => k.id), [1, 2, 4])
	const search = app({ name: "search", apis: [{ name: "search", title: "Search" }] as App["apis"] })
	assert.deepEqual(keysOf(search, keys).map((k) => k.id), [1, 3, 4])
})
