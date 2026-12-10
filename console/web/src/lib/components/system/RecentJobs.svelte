<!-- The node's recent jobs, newest first. A job's event brings the list up to date. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { when } from "#lib/format.ts"
	import { actorLabel, jobState, jobTitle } from "#lib/labels.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { tones } from "#lib/tones.ts"
	import type { Job } from "#lib/types.ts"

	const r = resource<Job[]>("/api/v1/jobs")

	const columns: Column<Job>[] = [
		{ id: "what", header: "What", value: (job) => jobTitle(job), class: "font-medium" },
		{ id: "state", header: "State", value: (job) => jobState(job.state), cell: stateCell, facet: {} },
		{ id: "actor", header: "Who", value: (job) => actorLabel(job.actor, job.actor_name), facet: {} },
		// Sorted by when it was asked for, which a node that doesn't know the date still has right.
		{
			id: "created_at",
			header: "When",
			value: (job) => job.id,
			cell: whenCell,
			class: "text-muted-foreground",
			searchable: false,
		},
		{
			id: "result",
			header: "Why it failed",
			value: (job) => (job.state === "failed" ? job.result : ""),
			class: "font-mono text-xs whitespace-normal wrap-anywhere",
		},
	]
</script>

{#snippet stateCell(job: Job)}
	<span class={job.state === "failed" ? tones.bad.text : job.state === "succeeded" ? "" : tones.warn.text}
		>{jobState(job.state)}</span
	>
{/snippet}

{#snippet whenCell(job: Job)}{when(job.created_at)}{/snippet}

<Panel title="Recent jobs">
	<ErrorNote error={r.error} />
	{#if r.data}
		<DataTable
			id="jobs"
			label="Recent jobs"
			data={r.data}
			{columns}
			rowId={(job) => String(job.id)}
			empty="Nothing yet."
			sort={{ id: "created_at", desc: true }}
		/>
	{/if}
</Panel>
