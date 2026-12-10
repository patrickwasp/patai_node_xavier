// The jobs that turn apps on and off, download them, change their APIs and their models, as one page follows them: one
// at a time, from a job already going when the page opened, until the page goes. How the apps are doing is the status,
// which refreshes itself on the apps event and on every job's (state/events.svelte.ts): nothing here asks on a timer.
import { onMount } from "svelte"
import { isAppJob, JOBS } from "#lib/apps.ts"
import { jobFinished } from "#lib/state/api.ts"
import { resource, type Resource } from "#lib/state/cache.svelte.ts"
import { JobRun } from "#lib/state/work.svelte.ts"
import type { Job, WorkloadStatus } from "#lib/types.ts"

/** How old the list of jobs may be to pick one up from it, as the cache counts an answer fresh. */
const FRESH_MS = 2_000

/** A page's job runner for its apps. Call it while the page's component starts. */
export function appJobs(status: Resource<WorkloadStatus>): JobRun {
	const run = new JobRun(() => void status.refresh())
	const jobs = resource<Job[]>(JOBS)
	onMount(() => {
		void (async () => {
			// One kept a while may say a job is going that has finished since.
			if (Date.now() - jobs.checked > FRESH_MS) await jobs.refresh()
			const open = jobs.data?.find((job) => isAppJob(job) && !jobFinished(job))
			if (open && !run.busy) void run.follow(open)
		})()
		return () => run.dispose()
	})
	return run
}
