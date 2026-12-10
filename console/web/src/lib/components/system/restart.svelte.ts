// Restarting the node, or following a job that restarts it (a rename), until its console is back. Meanwhile losing the
// node is expected, so the page doesn't leave for the sign-in page; once it's back on a new boot, the page loads again
// from the node, which signs in again if it has to.
import { api, ApiError, holdSignIn, plainError, sleep, startJob } from "#lib/state/api.ts"
import { events } from "#lib/state/events.svelte.ts"
import type { Identity, Job } from "#lib/types.ts"

const RESTART_POLL_MS = 2_000
const RESTART_SLOW_MS = 4 * 60_000
const LOOK_TIMEOUT_MS = 5_000

function couldnt(job: Job): string {
	return job.result ? `The node couldn't restart: ${job.result}` : "The node couldn't restart."
}

export class Restart {
	restarting = $state(false)
	/** Gone longer than a restart takes. */
	slow = $state(false)
	error = $state<string | null>(null)
	private alive = true
	private letGo: (() => void) | null = null

	async restart() {
		this.error = null
		this.restarting = true
		this.hold()
		let job: Job
		try {
			job = await startJob("/api/v1/reboot")
		} catch (failure) {
			this.stop(plainError(failure))
			return
		}
		await this.follow(job)
	}

	/** Follows a job that restarts the node, however it was started. */
	async follow(job: Job) {
		this.error = null
		this.restarting = true
		this.slow = false
		this.hold()
		// The job stays open across the restart: the next boot settles it. What shows the node has gone and come back is
		// its console not answering, then answering again; a job that failed before it went says so by its event.
		const since = Date.now()
		const release = (await api<Identity>("/api/identity", { anonymous: true, timeoutMs: LOOK_TIMEOUT_MS }).catch(() => null))
			?.release
		let away = false
		let failed: Job | null = null
		const stop = events.onJob((heard) => {
			if (heard.id !== job.id) return
			if (heard.state === "failed") failed = heard
			else if (heard.state === "succeeded") away = true
		})
		try {
			while (this.alive) {
				await sleep(RESTART_POLL_MS)
				if (!this.alive) return
				// With the stream down its event may not come, so the job is asked, as JobRun does.
				if (!away && !failed && events.state !== "connected") {
					try {
						const current = await api<Job>(`/api/v1/jobs/${job.id}`, { anonymous: true, timeoutMs: LOOK_TIMEOUT_MS })
						if (current.state === "failed") failed = current
						else if (current.state === "succeeded") away = true
					} catch (failure) {
						if (failure instanceof ApiError && (failure.status === 0 || failure.status === 401)) away = true
					}
				}
				if (failed) {
					this.stop(couldnt(failed))
					return
				}
				const back = await api<Identity>("/api/identity", { anonymous: true, timeoutMs: LOOK_TIMEOUT_MS }).catch(() => null)
				if (!back?.release) away = true
				else if (away || (release !== undefined && back.release !== release)) {
					// Back on a new boot. A rename that didn't take is settled as failed by then.
					const settled = await api<Job>(`/api/v1/jobs/${job.id}`, { anonymous: true, timeoutMs: LOOK_TIMEOUT_MS }).catch(
						() => null,
					)
					if (settled?.state === "failed") {
						this.stop(couldnt(settled))
						return
					}
					window.location.reload()
					return
				}
				if (Date.now() - since > RESTART_SLOW_MS) this.slow = true
			}
		} finally {
			stop()
		}
	}

	/** Stops following, when its page goes. */
	dispose() {
		this.alive = false
		this.letGo?.()
		this.letGo = null
	}

	private hold() {
		this.letGo ??= holdSignIn()
	}

	private stop(error: string) {
		this.restarting = false
		this.error = error
		this.letGo?.()
		this.letGo = null
	}
}
