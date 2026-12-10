// What the console has heard from the node, kept between pages: each GET's last answer, by its path. A page reads it at
// once, so going back to one is instant, and asks again in the background, taking the newer answer in place. The page's
// first data (bootstrap.ts) fills it before anything renders, and /api/events says what to ask again (events.svelte.ts).
import { api, ApiError, plainError } from "./api.ts"
import { bootstrap } from "./bootstrap.ts"

export class Resource<T> {
	/** The last answer, kept while a new one is asked for. */
	data = $state<T | undefined>(undefined)
	/** What went wrong the last time, in a person's words; cleared by the next answer. */
	error = $state<string | null>(null)
	/** The last failure as the node said it, for the code. */
	failure = $state<ApiError | null>(null)
	/** When the last answer came, ms since the epoch; 0 before any. */
	at = 0
	/** When the node last answered this, with data or a refusal: how fresh what's shown is. */
	checked = 0
	private asking: Promise<void> | null = null

	constructor(readonly path: string) {}

	/** Asks again, unless an ask is already under way, and takes the answer in place. Never throws. */
	refresh(): Promise<void> {
		if (this.asking) return this.asking
		this.asking = (async () => {
			try {
				const data = await api<T>(this.path)
				this.data = data
				this.error = null
				this.failure = null
				this.at = Date.now()
			} catch (failure) {
				this.failure = failure instanceof ApiError ? failure : null
				this.error = plainError(failure)
			} finally {
				this.checked = Date.now()
				this.asking = null
			}
		})()
		return this.asking
	}

	/** An answer that came another way: a change's own answer, or an event. */
	set(data: T) {
		this.data = data
		this.error = null
		this.failure = null
		this.at = this.checked = Date.now()
	}

	get loaded(): boolean {
		return this.at > 0 || this.failure !== null
	}
}

const resources = new Map<string, Resource<unknown>>()
let seeded = false

/** The page's first data, put in once. */
function seed() {
	if (seeded) return
	seeded = true
	const boot = bootstrap()
	if (!boot) return
	const now = Date.now()
	const identity = new Resource<unknown>("/api/identity")
	identity.data = boot.identity
	identity.at = identity.checked = now
	resources.set("/api/identity", identity)
	for (const [path, data] of Object.entries(boot.data)) {
		const r = new Resource<unknown>(path)
		r.data = data
		r.at = r.checked = now
		resources.set(path, r)
	}
	for (const [path, failure] of Object.entries(boot.errors ?? {})) {
		if (resources.has(path)) continue
		const r = new Resource<unknown>(path)
		r.failure = new ApiError(failure.status, failure.code, failure.code)
		r.error = plainError(r.failure)
		// A refusal that came with the page is as fresh as an answer: it isn't asked again at once.
		r.checked = now
		resources.set(path, r)
	}
}

/** The kept answer to a GET, made empty the first time it's asked for. */
export function resource<T>(path: string): Resource<T> {
	seed()
	let r = resources.get(path)
	if (!r) {
		r = new Resource<unknown>(path)
		resources.set(path, r)
	}
	return r as Resource<T>
}

/** How long an answer is shown without asking again on a page change. Events say when anything changes sooner. */
const FRESH_MS = 2_000

/**
 * What a page needs before it shows: each GET's answer, from memory if there is one, or asked for and waited on. One
 * kept a while is asked again in the background. Never throws: a failure is the resource's error, shown in its place.
 */
export async function need(...paths: string[]): Promise<void> {
	const waits: Promise<void>[] = []
	for (const path of paths) {
		const r = resource(path)
		if (!r.loaded) waits.push(r.refresh())
		else if (Date.now() - r.checked > FRESH_MS) void r.refresh()
	}
	await Promise.all(waits)
}

/** Asks again for whichever of these paths have been asked for before; a path ending in * is a prefix. */
export function refreshKnown(paths: string[]): void {
	for (const [path, r] of resources) {
		if (paths.some((p) => (p.endsWith("*") ? path.startsWith(p.slice(0, -1)) : path === p))) void r.refresh()
	}
}

/** Asks again for everything kept. */
export function refreshAll(): void {
	for (const r of resources.values()) void r.refresh()
}

/** Forgets an answer, so the next page that needs it asks. */
export function forget(path: string): void {
	resources.delete(path)
}
