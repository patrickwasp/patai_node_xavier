import assert from "node:assert/strict"
import { test } from "node:test"

import {
	accountFor,
	appMemory,
	appState,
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

test("an app that's on and answering says so", () => {
	assert.deepEqual(appState(app(), status([stack("llm")])), { text: "Running and answering", level: "good" })
})

test("a download comes first, on or off", () => {
	assert.equal(appState(app({ on: false }), status([stack("llm")], download)).text, "Downloading")
	assert.equal(fetching(download, ["other"]), null)
	assert.equal(fetching({ ...download, step: "failed" }, ["llm"]), null)
})

test("a service not running yet makes the app partly running, by the name its API gives it", () => {
	const down = stack("img", { services: [{ ...stack("img").services[0], state: "exited" }] })
	const a = app({
		running: ["llm", "img"],
		apis: [{ name: "images", title: "Images", about: "", service: "img", routes: [] }],
	})
	assert.deepEqual(appState(a, status([stack("llm"), down])), { text: "Partly running: Images not yet", level: "warn" })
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

test("an app's memory counts its own services, not every app's that's on", () => {
	const info = { ...status([stack("llm"), stack("search"), stack("images")]), memory: { budget: 28000, services: { llm: 16000, search: 170, images: 9000 } } }
	const chat = app({ running: ["llm", "search"] })
	assert.deepEqual(appMemory(chat, info), { parts: [["llm", 16000], ["search", 170]], total: 16170 })
	// A service it shares with another app is its own too.
	const api = app({ name: "ai-api", running: ["llm"] })
	assert.deepEqual(appMemory(api, info), { parts: [["llm", 16000]], total: 16000 })
	assert.equal(appMemory(chat, status([])), null)
})

test("an app's memory ends with the room reserved for its computer, running or not", () => {
	const memory = { budget: 27136, services: { llm: 16000, terminal: 512 }, reserved: { terminal: 512 } }
	const info = { ...status([stack("llm")]), memory }
	const chat = app({ running: ["llm"], apis: [{ name: "chat", title: "Chat", service: "llm" }, { name: "terminal", title: "Computer", service: "terminal", person: true }] as App["apis"] })
	assert.deepEqual(appMemory(chat, info), { parts: [["llm", 16000], ["terminal", 512]], total: 16512 })
	// Not another app's.
	assert.deepEqual(appMemory(app({ name: "ai-api", running: ["llm"] }), info), { parts: [["llm", 16000]], total: 16000 })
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
