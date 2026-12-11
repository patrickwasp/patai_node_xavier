<!-- How a job went: under way, or failed with what it said. Done says nothing: the state changing shows it (patai_docs
     design/node-ui/apps-plan.md, States). -->
<script lang="ts">
	import Notice from "#lib/components/Notice.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { jobTitle } from "#lib/labels.ts"
	import { jobFinished } from "#lib/state/api.ts"
	import type { Job } from "#lib/types.ts"

	let { job }: { job: Job } = $props()
	const title = $derived(jobTitle(job))
</script>

{#if !jobFinished(job)}
	<div role="status" class="flex items-center gap-2 text-sm">
		<Spinner class="size-4" />{title}: {job.state === "queued" ? "waiting its turn" : "in progress"}…
	</div>
{:else if job.state === "failed"}
	{#if job.result}
		<Notice level="bad" title="{title}: that didn't work">
			<p class="font-mono text-xs">{job.result}</p>
		</Notice>
	{:else}
		<Notice level="bad" title="{title}: that didn't work" />
	{/if}
{/if}
