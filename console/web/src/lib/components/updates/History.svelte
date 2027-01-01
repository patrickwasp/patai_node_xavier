<!-- Every install this node has tried, newest first, and those it went back from. -->
<script lang="ts">
	import Section from "#lib/components/list/Section.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { when } from "#lib/format.ts"
	import { installSource, installState } from "#lib/labels.ts"
	import { tones } from "#lib/tones.ts"
	import type { Rollback } from "#lib/report.ts"
	import type { Updates } from "#lib/types.ts"
	import { installs, type Installed } from "#lib/updates.ts"

	let { updates, rollbacks }: { updates: Updates; rollbacks: Rollback[] } = $props()
	// A node may not know the date, so the order it lists installs in is the true one.
	const history = $derived(installs(updates.history, rollbacks))
	const stateOf = (install: Installed) => (install.back === null ? installState(install.state) : "Went back")

	const columns: Column<Installed>[] = [
		{ id: "version", header: "Release", value: (install) => install.version, class: "font-medium" },
		{ id: "state", header: "State", value: stateOf, cell: stateCell, facet: {} },
		{ id: "source", header: "How", value: (install) => installSource(install.source), facet: {} },
		// Newest first in the list, so a later one has a smaller place in it.
		{
			id: "time",
			header: "When",
			value: (install) => -install.order,
			cell: whenCell,
			class: "text-muted-foreground",
			searchable: false,
		},
		{
			id: "detail",
			header: "Why it failed",
			value: (install) => (install.state === "failed" ? install.detail : (install.back ?? "")),
			class: "font-mono text-xs whitespace-normal wrap-anywhere",
		},
	]
</script>

{#snippet stateCell(install: Installed)}
	<span class={install.state === "failed" ? tones.bad.text : install.state === "ok" && install.back === null ? "" : tones.warn.text}
		>{stateOf(install)}</span
	>
{/snippet}

{#snippet whenCell(install: Installed)}{when(install.time)}{/snippet}

{#if history.length > 0}
	<Section title="History">
		<DataTable
			id="installs"
			label="History"
			data={history}
			{columns}
			rowId={(install) => String(install.order)}
			empty="Nothing yet"
			sort={{ id: "time", desc: true }}
		/>
	</Section>
{/if}
