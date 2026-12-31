<!-- Every install this node has tried, newest first. -->
<script lang="ts">
	import Section from "#lib/components/list/Section.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { when } from "#lib/format.ts"
	import { installSource, installState } from "#lib/labels.ts"
	import { tones } from "#lib/tones.ts"
	import type { UpdateInstall, Updates } from "#lib/types.ts"

	type Install = UpdateInstall & { order: number }

	let { updates }: { updates: Updates } = $props()
	// A node may not know the date, so the order it lists installs in is the true one.
	const history = $derived(updates.history.map((install, order) => ({ ...install, order })))

	const columns: Column<Install>[] = [
		{ id: "version", header: "Release", value: (install) => install.version, class: "font-medium" },
		{ id: "state", header: "State", value: (install) => installState(install.state), cell: stateCell, facet: {} },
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
			value: (install) => (install.state === "failed" ? install.detail : ""),
			class: "font-mono text-xs whitespace-normal wrap-anywhere",
		},
	]
</script>

{#snippet stateCell(install: Install)}
	<span class={install.state === "failed" ? tones.bad.text : install.state === "ok" ? "" : tones.warn.text}
		>{installState(install.state)}</span
	>
{/snippet}

{#snippet whenCell(install: Install)}{when(install.time)}{/snippet}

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
