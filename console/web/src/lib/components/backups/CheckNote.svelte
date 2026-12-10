<!-- A check, in one place from its start to its result, the same size throughout. -->
<script lang="ts">
	import Notice from "#lib/components/Notice.svelte"
	import type { Listed, Running } from "#lib/backups.ts"
	import { bytes, sentence, when } from "#lib/format.ts"
	import type { Job } from "#lib/types.ts"

	let {
		of,
		job,
		busy,
		error,
		running,
	}: { of: Listed; job: Job | null; busy: boolean; error: string | null; running: Running | null } = $props()
	const made = $derived(when(of.created) ?? "")
	const read = $derived(job && running?.job === job.id && running.bytes > 0 ? running : null)
</script>

{#if busy || !job}
	<Notice busy level="unknown" title="Checking the backup of {made}">
		{read
			? read.size
				? `${bytes(read.bytes)} of ${bytes(read.size)} read.`
				: `${bytes(read.bytes)} read.`
			: job?.state === "queued"
				? "Waiting to start."
				: "Reading it back."}
	</Notice>
{:else if error}
	<Notice level="bad" title="Checking the backup of {made}">{error}</Notice>
{:else}
	{@const failed = job.state === "failed"}
	<Notice level={failed ? "bad" : "good"} title="Checked the backup of {made}">
		{sentence(job.result || (failed ? "it couldn't be checked" : "whole"))}
	</Notice>
{/if}
