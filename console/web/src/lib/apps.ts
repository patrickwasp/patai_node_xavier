// Apps in words (components/apps): what each is doing, where to reach it, its services, models, settings and keys, from
// GET /api/v1/workloads/status.
import { atPort } from "./browser.ts"
import { bytes, capitalise } from "./format.ts"
import type { Level } from "./needs.ts"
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

/** How long a service may be up and not answering before it's the owner's to look at, not still starting. */
export const SLOW_START_MS = 3 * 60_000

/** An app's status in words, for its row and its page: what it's doing, its level, and, when the owner is needed, what
 * for (NEEDS YOU, patai_docs design/node-ui/apps-plan.md). "On" says nothing more: all is well. */
export type AppStatus = { text: string; level: Level; needs?: string; progress?: number }

/** The services an app runs when it's on, as its APIs are now: its own, and those of its APIs that are on. */
export function servicesOf(app: App): string[] {
	if (app.on) return app.running
	const out = [...(app.services ?? [])]
	for (const api of app.apis) {
		if ((api.always || app.apis_on.includes(api.name)) && !out.includes(api.service)) out.push(api.service)
	}
	return out
}

/** What an app has still to download before it can run: its services' software and the models they keep. */
export function downloadSize(app: App, info: WorkloadStatus): number {
	let size = 0
	for (const name of servicesOf(app)) {
		const stack = info.stacks.find((item) => item.name === name)
		if (!stack) continue
		if (!stack.image.here) size += stack.image.size - (stack.image.partial ?? 0)
		for (const model of stack.models) if (model.kept && !model.here) size += model.size - (model.partial ?? 0)
	}
	return size
}

/** Whether an app has what it needs to run: each of its services' software, and the model each one-model service runs.
 * Other models a service keeps may still be to download; Turn on gets them, but the app runs without them. */
export function runnable(app: App, info: WorkloadStatus): boolean {
	return servicesOf(app).every((name) => {
		const stack = info.stacks.find((item) => item.name === name)
		if (!stack) return true
		const model = stack.one_model ? stack.models.find((item) => item.in_use) : undefined
		return stack.image.here && (!model || model.here)
	})
}

export function appStatus(app: App, info: WorkloadStatus, now = Date.now()): AppStatus {
	const services = servicesOf(app)
	const fetch = info.fetch && services.includes(info.fetch.stack) ? info.fetch : null
	const title = (service: string) => serviceTitle(app, service, info.stacks)
	if (fetch && FETCHING.includes(fetch.step)) {
		if (fetch.step === "checking" || fetch.step === "loading") return { text: "Getting ready", level: "unknown" }
		const progress = fetch.total > 0 ? fetch.done / fetch.total : undefined
		const amount = fetch.total > 0 ? `${bytes(fetch.done)} of ${bytes(fetch.total)}` : `${bytes(fetch.done)} so far`
		return { text: `Downloading · ${amount}`, level: "unknown", progress }
	}
	const card = info.memory?.graphics
	if (app.on && card?.budget === 0 && services.some((service) => (card.services[service] ?? 0) > 0)) {
		return { text: "Couldn't start", level: "warn", needs: `${app.title} needs an NVIDIA graphics card, and this node has none.` }
	}
	if (fetch?.step === "failed" && !fetch.adding) {
		return { text: "Couldn't download", level: "warn", needs: `${title(fetch.stack)} couldn't download. ${capitalise(fetch.detail)}.` }
	}
	if (!app.on) {
		if (runnable(app, info)) return { text: "Off", level: "unknown" }
		return { text: `Not downloaded · ${bytes(downloadSize(app, info))}`, level: "unknown" }
	}
	const stacks = stacksOf(app, info)
	const failed = stacks.find((stack) => stack.data?.record?.state === "failed")
	if (failed) return { text: "Couldn't start", level: "warn", needs: `${title(failed.name)} couldn't start. ${failed.data?.record?.error ?? ""}`.trim() }
	const up = stacks.flatMap((stack) => stack.services)
	if (up.length === 0 || up.some((service) => service.state !== "running")) return { text: "Starting", level: "unknown" }
	const silent = stacks.find((stack) =>
		stack.services.some(
			(service) =>
				service.healthy === false && service.started_at && now - Date.parse(service.started_at) > SLOW_START_MS,
		),
	)
	if (silent) return { text: "Not answering", level: "warn", needs: `${title(silent.name)} is running but not answering.` }
	if (up.some((service) => service.healthy === false)) return { text: "Starting", level: "unknown" }
	return { text: "On", level: "unknown" }
}

/** The other apps that are on and run a service too, by title. */
export function sharedWith(app: App, service: string, info: WorkloadStatus): string[] {
	return info.apps.filter((other) => other.on && other.name !== app.name && other.running.includes(service)).map((other) => other.title)
}

/** What an app's own services take, and what it shares with other apps that are on, by their measured peaks, in bytes;
 * and the room the node keeps for its APIs' computers while they're on, whether one runs or not ("Computer, reserved"),
 * by service, counted once and not again as its own. And what they take of a graphics card's own memory. */
export function memorySplit(
	app: App,
	info: WorkloadStatus,
): { own: number; shared: number; reserved: [string, number][]; graphics?: number } | null {
	const memory = info.memory
	if (!memory || !app.on) return null
	const held = memory.reserved ?? {}
	let own = 0
	let shared = 0
	for (const service of app.running) {
		const mib = memory.services[service]
		if (mib === undefined || service in held) continue
		if (sharedWith(app, service, info).length > 0) shared += mib * MIB
		else own += mib * MIB
	}
	const reserved = [...new Set(app.apis.map((api) => api.service))]
		.filter((service) => service in held)
		.map((service): [string, number] => [service, held[service] * MIB])
	const card = memory.graphics
	if (!card) return { own, shared, reserved }
	return { own, shared, reserved, graphics: app.running.reduce((sum, service) => sum + (card.services[service] ?? 0) * MIB, 0) }
}

const MIB = 1 << 20

/** A job on an app, in the words its row and head say while it runs. */
export function jobWords(kind: string): string {
	return (
		{
			"workload-start": "Turning on…",
			"workload-stop": "Turning off…",
			"workload-fetch": "Starting the download…",
			"workload-fetch-cancel": "Stopping the download…",
			"app-api-on": "Turning on…",
			"app-api-off": "Turning off…",
			"model-use": "Changing the model…",
			"model-fetch": "Starting the download…",
			"model-remove": "Removing…",
		}[kind] ?? "Working…"
	)
}

/** An app's page, and the pages under it. */
export const appPath = (name: string, rest = "") => `/apps/${encodeURIComponent(name)}/${rest}`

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

/** A model's title, where the node has one for its file: a request and a job name the file. */
export function modelTitle(file: string, info: Pick<WorkloadStatus, "stacks"> | undefined): string {
	for (const stack of info?.stacks ?? []) {
		const model = stack.models.find((each) => each.name === file)
		if (model?.title) return model.title
	}
	return file
}
