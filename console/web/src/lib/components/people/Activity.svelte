<!-- What the trail holds about the person: what owners see of them. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { capitalise, when } from "#lib/format.ts"
	import { auditAction, auditRefused, wayLabel } from "#lib/labels.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { AuditEntry } from "#lib/types.ts"

	const list = resource<AuditEntry[]>("/_patai/api/activity")
	const columns: Column<AuditEntry>[] = [
		// In the trail's order: a node that didn't know the date wrote some of them.
		{
			id: "at",
			header: "When",
			value: (e) => when(e.at) ?? "No date",
			sortBy: (e) => e.seq,
			searchable: false,
			class: "text-xs text-muted-foreground",
		},
		{ id: "action", header: "What", value: (e) => auditAction(e.action, auditRefused(e)), facet: {}, title: true },
		{ id: "by", header: "By", value: (e) => (e.actor_name && e.actor !== `person:${e.person}` ? e.actor_name : "") },
		{ id: "device", header: "Device", value: (e) => e.device },
		{
			id: "source",
			header: "From",
			value: (e) => (e.way ? `${e.source} · ${wayLabel(e.way)}` : e.source),
			class: "font-mono text-xs",
		},
		{
			id: "result",
			header: "Result",
			value: (e) => capitalise(e.result) + (e.count > 1 ? ` ×${e.count}` : ""),
			facet: {},
			folded: (e) => auditRefused(e) || e.count > 1,
		},
	]
</script>

<Section title="Activity" note="Kept 90 days.">
	<ErrorNote error={list.error} />
	{#if list.data}
		<DataTable
			id="my-activity"
			label="Activity"
			data={list.data}
			{columns}
			rowId={(e) => String(e.seq)}
			empty="Nothing yet"
			sort={{ id: "at", desc: true }}
			pageSize={10}
		/>
	{/if}
</Section>
