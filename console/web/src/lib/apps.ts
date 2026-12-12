// Apps in words (components/apps): what each is doing, where to reach it, its services, models, settings and keys, from
// GET /api/v1/workloads/status.
import { atPort } from "./browser.ts"
import { bytes } from "./format.ts"
import type { Level } from "./health.ts"
import type {
	APIKey,
	App,
	Job,
	KeyLimits,
	SettingValue,
	WorkloadFetch,
	WorkloadModel,
	WorkloadPart,
	WorkloadSetting,
	WorkloadStack,
	WorkloadStatus,
} from "./types.ts"

export const STATUS = "/api/v1/workloads/status"
export const JOBS = "/api/v1/jobs"
export const KEYS = "/api/v1/keys"
export const OUTSIDE = "/api/v1/outside"
/** Every app's use today, in one answer. */
export const TODAY = "/api/v1/usage?by=app"

/** A job that starts, stops or downloads an app, or changes its APIs or models. */
export function isAppJob(job: Pick<Job, "kind">): boolean {
	return /^(workload|model|app)-/.test(job.kind)
}

/** Where to reach an app: its own web pages, on a port of their own at the node's name, or its APIs through the
 * console's gateway, at the node's address. */
export function address(app: App): { url: string; note: string; open: boolean } | null {
	if (app.ui) {
		return { url: atPort(String(app.ui.port)), note: "Each person signs in with their own account.", open: true }
	}
	if (app.apis.length > 0 && !app.key) {
		return { url: atPort("", "/v1"), note: "OpenAI-compatible. Programs send an API key as a bearer token.", open: false }
	}
	return null
}

const FETCHING: WorkloadFetch["step"][] = ["image", "model", "checking", "loading"]

/** The download going on for one of these services, if there is one. */
export function fetching(fetch: WorkloadFetch | null | undefined, services: string[]): WorkloadFetch | null {
	return fetch && services.includes(fetch.stack) && FETCHING.includes(fetch.step) ? fetch : null
}

/** The services an app runs now, as the status has them. */
export function stacksOf(app: App, info: WorkloadStatus): WorkloadStack[] {
	return app.running.map((name) => info.stacks.find((stack) => stack.name === name)).filter((stack) => stack !== undefined)
}

/** What an app's own services need now, by their measured peaks in MiB, in the app's order: none of another app's.
 * Last, the room reserved for its computer while that API is on, whether one runs or not. */
export function appMemory(app: App, info: WorkloadStatus): { parts: [string, number][]; total: number } | null {
	const memory = info.memory
	if (!memory) return null
	const reserved = memory.reserved ?? {}
	const services = [...app.running, ...app.apis.map((api) => api.service).filter((service) => service in reserved)]
	const parts = [...new Set(services)]
		.filter((service) => service in memory.services)
		.map((service): [string, number] => [service, memory.services[service]])
	return { parts, total: parts.reduce((sum, [, mib]) => sum + mib, 0) }
}

/** What an app is doing, from its services as they run now. */
export function appState(app: App, info: WorkloadStatus): { text: string; level: Level } {
	if (fetching(info.fetch, app.running)) return { text: "Downloading", level: "unknown" }
	if (!app.on) return { text: "Off", level: "unknown" }
	const stacks = stacksOf(app, info)
	if (stacks.some((stack) => stack.data?.record?.state === "failed")) return { text: "Couldn't start", level: "warn" }
	const running = stacks.filter((stack) => stack.services.some((service) => service.state === "running"))
	if (running.length === 0) {
		if (info.fetch?.step === "failed" && app.running.includes(info.fetch.stack)) return { text: "Couldn't start", level: "warn" }
		return { text: "Starting", level: "unknown" }
	}
	if (running.length < app.running.length) {
		const down = stacks.filter((stack) => !running.includes(stack)).map((stack) => serviceTitle(app, stack.name, info.stacks))
		return { text: `Partly running: ${down.join(", ")} not yet`, level: "warn" }
	}
	if (stacks.some((stack) => stack.services.some((service) => service.healthy === false))) {
		return { text: "Running, but not answering yet", level: "warn" }
	}
	return { text: "Running and answering", level: "good" }
}

/** A service by what it does for the app: the API it serves, or its own title, from the node's services. Never its
 * recipe's name: a service another app runs is named as that app names it. */
export function serviceTitle(app: App, service: string, stacks: WorkloadStack[]): string {
	const api = app.apis.find((item) => item.service === service)
	return api ? api.title : (stacks.find((stack) => stack.name === service)?.title ?? service)
}

/** The service that makes the app's owner account at its first start, while that's still to be given: its secrets
 * given once, none of them used. */
export function accountFor(app: App, info: WorkloadStatus): WorkloadStack | null {
	for (const name of app.services ?? []) {
		const stack = info.stacks.find((item) => item.name === name)
		const once = stack?.secrets.filter((secret) => secret.once) ?? []
		if (stack && once.length > 0 && !once.some((secret) => secret.used) && !once.every((secret) => secret.set)) return stack
	}
	return null
}

export const SERVICE_STATES: Record<string, string> = {
	running: "Running",
	restarting: "Restarting",
	exited: "Stopped",
	created: "Made, not started",
	paused: "Paused",
	dead: "Failed",
	absent: "Not started",
}

export function partState(part: WorkloadPart): string {
	if (part.here) return "On this node"
	if (part.unchecked) return "On this node, to be checked"
	if (part.partial) return `${bytes(part.partial)} of ${bytes(part.size)} so far`
	return `${bytes(part.size)} to download`
}

export function modelState(model: WorkloadModel): string {
	if (model.here) return `${bytes(model.size)}, on this node`
	if (model.unchecked) return "On this node, to be checked"
	if (model.partial) return `${bytes(model.partial)} of ${bytes(model.size)} so far`
	if (model.kept) return `${bytes(model.size)}, downloads at the next start`
	return `${bytes(model.size)}, not downloaded`
}

export const FORMAT_NAMES: Record<string, { label: string; extension: string }> = {
	gguf: { label: "GGUF", extension: ".gguf" },
	safetensors: { label: "safetensors", extension: ".safetensors" },
}

/** A setting's value in words. */
export function shown(setting: WorkloadSetting, value: SettingValue): string {
	if (value === null) return "Model's"
	const label = setting.labels?.[String(value)]
	if (label) return label
	if (typeof value === "boolean") return value ? "On" : "Off"
	if (typeof value === "number") return `${value.toLocaleString()}${setting.unit ? ` ${setting.unit}` : ""}`
	return value.charAt(0).toUpperCase() + value.slice(1)
}

/** The choices a setting has for this model: its own, or none, up to the model's limit. */
export function choicesOf(setting: WorkloadSetting, limit?: number): (number | string)[] | null {
	if (!setting.choices) return null
	return setting.choices.filter((choice) => typeof choice !== "number" || limit === undefined || choice <= limit)
}

/** One option of a choice setting: its value, and whether it's more than this model takes. */
export type SettingOption = { value: SettingValue; over: boolean }

/**
 * A choice setting's options for this model: its choices up to the model's limit, "Model's" when nothing is set, and
 * the value it has now, kept in its place even when it's over the limit, so the list always shows what's set.
 */
export function settingOptions(setting: WorkloadSetting, value: SettingValue, limit?: number): SettingOption[] | null {
	const choices = choicesOf(setting, limit)
	if (!choices) return null
	const options: SettingOption[] = choices.map((choice) => ({ value: choice, over: false }))
	if (value === null) return [{ value: null, over: false }, ...options]
	if (!options.some((option) => option.value === value)) {
		const kept = { value, over: typeof value === "number" && limit !== undefined && value > limit }
		const at = typeof value === "number" ? options.findIndex((o) => typeof o.value === "number" && o.value > value) : -1
		options.splice(at < 0 ? options.length : at, 0, kept)
	}
	return options
}

/** A choice in a list: its value in words, and so if it's more than this model takes. */
export function optionWords(setting: WorkloadSetting, option: SettingOption): string {
	return option.over ? `${shown(setting, option.value)} (over this model's limit)` : shown(setting, option.value)
}

/** The keys that reach an app's APIs: those limited to one of them, and those with no limit on APIs, which reach every
 * API, this app's included. Another app's keys aren't this app's. */
export function keysOf(app: App, keys: APIKey[]): APIKey[] {
	const mine = new Set(app.apis.map((item) => item.name))
	return keys.filter((key) => key.limits.apis.length === 0 || key.limits.apis.some((name) => mine.has(name)))
}

/** A request's size is set in MB, as the console shows every size. */
export const MB = 1_000_000

export function expired(key: APIKey): boolean {
	return key.expires_at !== null && new Date(key.expires_at).getTime() < Date.now()
}

/** A key's limits other than its APIs, in a line. */
export function limitWords(limits: KeyLimits): string {
	const words = [
		limits.max_concurrent > 0 && `${limits.max_concurrent} at once`,
		limits.max_body > 0 && `requests to ${bytes(limits.max_body)}`,
		limits.tokens_per_day > 0 && `${limits.tokens_per_day.toLocaleString()} tokens a day`,
		limits.images_per_day > 0 && `${limits.images_per_day.toLocaleString()} images a day`,
	]
	return words.filter(Boolean).join(" · ") || "None"
}
