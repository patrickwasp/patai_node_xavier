// The node's word that something changed (GET /api/events, console/internal/api/events.go). One stream for the whole
// page: a topic says which GETs to ask again, and a job comes as itself. While the stream is down, what's kept is asked
// again now and then instead, and all of it when the stream is back.
import type { Job } from "../types.ts"
import { leaveForSignIn } from "./api.ts"
import { refreshAll, refreshKnown } from "./cache.svelte.ts"

/** Each topic's GETs (events.go). */
const TOPICS: Record<string, string[]> = {
	updates: ["/api/v1/updates"],
	apps: ["/api/v1/workloads/status", "/_patai/api/me", "/api/v1/workloads"],
	network: ["/api/v1/network"],
	power: ["/api/v1/power-mode"],
	clock: ["/api/v1/clock"],
	disk: ["/api/v1/disk"],
	status: ["/api/v1/status"],
	"backup-disks": ["/api/v1/backups/disks"],
	"ssh-keys": ["/api/v1/ssh-keys"],
	logs: ["/api/v1/logs"],
	// A job finishing can change what an owner's pages show: the last backup, an install, an app on or off.
	job: ["/api/v1/jobs", "/api/v1/backups", "/api/v1/updates", "/api/v1/workloads/status"],
}

export type Connection = "connecting" | "connected" | "reconnecting"

class Events {
	state = $state<Connection>("connecting")
	private source: EventSource | null = null
	private versions: Record<string, number> = {}
	private jobWatchers = new Set<(job: Job) => void>()
	private retry = 0
	private retryTimer: ReturnType<typeof setTimeout> | undefined
	private pollTimer: ReturnType<typeof setInterval> | undefined
	private started = false

	/** Starts the stream, once. */
	start() {
		if (this.started || typeof EventSource === "undefined") return
		this.started = true
		this.open()
		document.addEventListener("visibilitychange", () => {
			// A tab that comes back after a while catches up at once.
			if (!document.hidden && this.state !== "connected") this.reopen(0)
		})
	}

	/** Hears of every job as it changes, until the returned func is called. */
	onJob(watch: (job: Job) => void): () => void {
		this.jobWatchers.add(watch)
		return () => this.jobWatchers.delete(watch)
	}

	private open() {
		const source = new EventSource("/api/events")
		this.source = source
		source.addEventListener("hello", (event) => {
			const { versions } = JSON.parse((event as MessageEvent).data) as { versions: Record<string, number> }
			const back = this.state === "reconnecting"
			this.state = "connected"
			this.retry = 0
			this.stopPolling()
			// Back after a gap: ask again for what changed meanwhile, or everything if it can't tell.
			if (back) {
				const changed = Object.keys(versions).filter((topic) => versions[topic] !== this.versions[topic])
				if (Object.keys(this.versions).length === 0) refreshAll()
				else for (const topic of changed) refreshKnown(TOPICS[topic] ?? [])
			}
			this.versions = versions
		})
		for (const topic of Object.keys(TOPICS)) {
			source.addEventListener(topic, (event) => {
				const data = JSON.parse((event as MessageEvent).data)
				if (topic === "job") {
					for (const watch of this.jobWatchers) watch(data as Job)
				} else if (typeof data.v === "number") {
					this.versions[topic] = data.v
				}
				refreshKnown(TOPICS[topic])
			})
		}
		source.addEventListener("session", () => {
			source.close()
			void leaveForSignIn()
		})
		source.onerror = () => {
			// EventSource tries again by itself after a dropped stream, but not after a refusal.
			if (source.readyState === EventSource.CLOSED) this.reopen()
			this.state = "reconnecting"
			this.startPolling()
		}
	}

	private reopen(delay = Math.min(30_000, 1_000 * 2 ** this.retry++)) {
		this.source?.close()
		clearTimeout(this.retryTimer)
		this.retryTimer = setTimeout(() => this.open(), delay)
	}

	/** While the stream is down, what's kept is asked again every 15 s, if anyone's looking. */
	private startPolling() {
		if (this.pollTimer) return
		this.pollTimer = setInterval(() => {
			if (!document.hidden) refreshAll()
		}, 15_000)
	}

	private stopPolling() {
		clearInterval(this.pollTimer)
		this.pollTimer = undefined
	}
}

export const events = new Events()
