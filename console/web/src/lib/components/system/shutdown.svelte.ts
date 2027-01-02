// Shuts the node down and says when to unplug it. A refusal after the console stops means the kernel is still
// finishing; silence after that means it has halted. Seeing only silence, the page can't tell a halt from losing the
// network, and says so. Meanwhile losing the node is expected, so the page doesn't leave for the sign-in page.
import { api, holdSignIn, plainError, sleep, startJob } from "#lib/state/api.ts"
import { events } from "#lib/state/events.svelte.ts"
import { has } from "#lib/state/node.svelte.ts"
import type { Job } from "#lib/types.ts"

// From the bench (docs/console.md, Shutting down). The console stops after Docker, and from then until the kernel
// halts, a connection is refused at once. The moment nothing answers at all is when it halted, and the watchdog starts
// it again about 150 s after that.
const PROBE_MS = 500
const PROBE_TIMEOUT_MS = 2_000
const REFUSED_WITHIN_MS = 1_000
/** Looks in a row it takes to believe a refusal or a silence: one lost packet mustn't say unplug. */
const SURE = 2
export const UNPLUG_BY_S = 120
/** With no refusals seen, how long after the console went to say unplug anyway. */
export const UNSURE_WAIT_S = 30

export type Stage = "stopping" | "finishing" | "unplug" | "unsure" | "restarting" | "back"
type Probe = "answers" | "refused" | "silent"

/** One look at the node. Any reply is the console; a refusal comes back at once, from a kernel with nothing listening. */
async function probe(): Promise<Probe> {
	const sent = Date.now()
	try {
		await fetch("/api/identity", { cache: "no-store", signal: AbortSignal.timeout(PROBE_TIMEOUT_MS) })
		return "answers"
	} catch {
		return Date.now() - sent < REFUSED_WITHIN_MS ? "refused" : "silent"
	}
}

function couldnt(job: Job): string {
	return job.result ? `The node couldn't shut down: ${job.result}` : "The node couldn't shut down."
}

export class Shutdown {
	stage = $state<Stage | null>(null)
	/** When it went quiet, by this browser's clock. */
	since = $state<number | null>(null)
	error = $state<string | null>(null)
	private alive = true
	private letGo: (() => void) | null = null

	async shutdown() {
		this.error = null
		this.stage = "stopping"
		this.letGo ??= holdSignIn()
		let job: Job
		try {
			job = await startJob("/api/v1/shutdown")
		} catch (failure) {
			this.stop(plainError(failure))
			return
		}
		// Still stopping apps, unless the helper said no: its event says so.
		let failed: Job | null = null
		const unwatch = events.onJob((heard) => {
			if (heard.id === job.id && heard.state === "failed") failed = heard
		})
		try {
			// Refusals since it last answered, and silences in a row.
			let refusals = 0
			let quiet = 0
			let quietSince = 0
			let gone: number | null = null
			while (this.alive) {
				await sleep(PROBE_MS)
				if (!this.alive) return
				const sent = Date.now()
				const seen = await probe()
				if (gone !== null) {
					// Once it has gone quiet, a quick failure is the network forgetting the node, and only an answer counts.
					if (seen === "answers") {
						this.stage = "back"
						return
					}
					if (!has("power-off") && Date.now() - gone > UNPLUG_BY_S * 1000) this.stage = "restarting"
					continue
				}
				if (seen === "answers") {
					refusals = 0
					quiet = 0
					// With the stream down its event may not come, so the job is asked.
					if (!failed && events.state !== "connected") {
						const current = await api<Job>(`/api/v1/jobs/${job.id}`, { timeoutMs: PROBE_TIMEOUT_MS }).catch(() => null)
						if (current?.state === "failed") failed = current
					}
					if (failed) {
						this.stop(couldnt(failed))
						return
					}
					continue
				}
				if (seen === "refused") {
					refusals += 1
					quiet = 0
					if (refusals === SURE) this.stage = "finishing"
					continue
				}
				if (quiet === 0) quietSince = sent
				quiet += 1
				if (quiet < SURE) continue
				gone = quietSince
				this.since = gone
				this.stage = refusals >= SURE ? "unplug" : "unsure"
			}
		} finally {
			unwatch()
		}
	}

	/** Stops watching, when its page goes. */
	dispose() {
		this.alive = false
		this.letGo?.()
		this.letGo = null
	}

	private stop(error: string) {
		this.stage = null
		this.error = error
		this.letGo?.()
		this.letGo = null
	}
}
