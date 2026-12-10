// Work a page does: forms that ask the node something, jobs it follows to the end, and the few readings that change by
// the second (load, temperatures), asked for while the page is open and the tab is showing.
import type { Job } from "../types.ts"
import { api, jobFinished, plainError, sleep, startJob } from "./api.ts"
import { events } from "./events.svelte.ts"

/** A form's action: whether it's running, and what went wrong to show. */
export class Submit {
	busy = $state(false)
	error = $state<string | null>(null)

	constructor(private action: (form: FormData, element: HTMLFormElement) => Promise<void>) {}

	onsubmit = async (event: SubmitEvent) => {
		event.preventDefault()
		if (this.busy) return
		const element = event.currentTarget as HTMLFormElement
		this.busy = true
		this.error = null
		try {
			await this.action(new FormData(element), element)
		} catch (failure) {
			this.error = plainError(failure)
		} finally {
			this.busy = false
		}
	}

	/** Runs the action outside a form: a button's. */
	async run(action: () => Promise<void>) {
		if (this.busy) return
		this.busy = true
		this.error = null
		try {
			await action()
		} catch (failure) {
			this.error = plainError(failure)
		} finally {
			this.busy = false
		}
	}

	reset() {
		this.error = null
	}
}

export function field(form: FormData, name: string): string {
	const value = form.get(name)
	return typeof value === "string" ? value : ""
}

/** How long a job may go unheard of before it's given up on: a minute. */
const JOB_GIVE_UP_MS = 60_000

/** Starts jobs and follows one at a time to the end: by its events, and by asking now and then when they're down. */
export class JobRun {
	job = $state<Job | null>(null)
	busy = $state(false)
	error = $state<string | null>(null)
	private alive = true

	constructor(private onFinished?: (job: Job) => void) {}

	async start(path: string, body?: unknown) {
		this.busy = true
		this.error = null
		this.job = null
		try {
			await this.follow(await startJob(path, body))
		} catch (failure) {
			this.busy = false
			this.error = plainError(failure)
		}
	}

	/** Follows a job already started, until it's finished. */
	async follow(first: Job): Promise<void> {
		this.job = first
		this.busy = true
		this.error = null
		let current = first
		let heard = Date.now()
		const stop = events.onJob((job) => {
			if (job.id !== current.id) return
			current = job
			heard = Date.now()
			if (this.alive) this.job = job
		})
		try {
			while (this.alive && !jobFinished(current)) {
				await sleep(events.state === "connected" ? 5_000 : 2_000)
				if (jobFinished(current) || !this.alive) break
				try {
					current = await api<Job>(`/api/v1/jobs/${current.id}`)
					heard = Date.now()
					if (this.alive) this.job = current
				} catch (failure) {
					if (Date.now() - heard > JOB_GIVE_UP_MS) {
						if (this.alive) this.error = plainError(failure)
						break
					}
				}
			}
		} finally {
			stop()
		}
		if (!this.alive) return
		this.busy = false
		if (jobFinished(current)) this.onFinished?.(current)
	}

	/** Stops following, when its page goes. */
	dispose() {
		this.alive = false
	}
}

/** Runs task now and every everyMs while the tab is showing, never overlapping, until the returned func is called. */
export function every(task: () => Promise<unknown>, everyMs: number): () => void {
	let timer: ReturnType<typeof setTimeout> | undefined
	let stopped = false
	let running = false
	const run = async () => {
		if (running || stopped) return
		running = true
		await task().catch(() => {})
		running = false
		if (!stopped) timer = setTimeout(tick, everyMs)
	}
	const tick = () => {
		if (document.hidden) timer = setTimeout(tick, everyMs)
		else void run()
	}
	const shown = () => {
		if (!document.hidden) {
			clearTimeout(timer)
			void run()
		}
	}
	timer = setTimeout(tick, everyMs)
	document.addEventListener("visibilitychange", shown)
	return () => {
		stopped = true
		clearTimeout(timer)
		document.removeEventListener("visibilitychange", shown)
	}
}
