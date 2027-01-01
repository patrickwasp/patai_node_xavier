<!-- A person's sign-ins: their own on Account, or anyone's for an owner. Each can be signed out. -->
<script lang="ts">
	import LogOut from "@lucide/svelte/icons/log-out"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { when } from "#lib/format.ts"
	import { appTitle, howLabel, wayLabel } from "#lib/labels.ts"
	import type { Device } from "#lib/types.ts"

	let {
		id,
		devices,
		current,
		onsignout,
	}: {
		/** Names the table, to keep each viewer's choice of columns. */
		id: string
		devices: Device[]
		/** The one this page is signed in with, on Account. */
		current?: number
		onsignout: (device: Device) => void
	} = $props()

	const columns: Column<Device>[] = [
		{ id: "device", header: "Device", value: (d) => d.device, cell: deviceCell, class: "min-w-32 font-medium whitespace-normal wrap-anywhere" },
		{ id: "apps", header: "Apps", value: (d) => d.apps.map(appTitle).join(", ") },
		{ id: "how", header: "Signed in with", value: (d) => howLabel(d.how), facet: {} },
		{ id: "address", header: "From", value: (d) => `${d.address} · ${wayLabel(d.way)}`, class: "font-mono text-xs" },
		{ id: "used_at", header: "Last used", value: (d) => d.used_at, cell: usedCell, searchable: false, lead: "Used" },
		{
			id: "created_at",
			header: "Signed in",
			value: (d) => d.created_at,
			cell: createdCell,
			searchable: false,
			hidden: true,
		},
		{ id: "actions", header: "Actions", cell: actionsCell, actions: true },
	]
</script>

{#snippet deviceCell(d: Device)}
	{d.device || (d.kind === "phone" ? "Phone" : "Browser")}{#if d.id === current}<span
			class="font-normal text-muted-foreground">{" (this one)"}</span
		>{/if}
{/snippet}
{#snippet usedCell(d: Device)}{when(d.used_at)}{/snippet}
{#snippet createdCell(d: Device)}{when(d.created_at)}{/snippet}
{#snippet actionsCell(d: Device)}
	<RowActions label="Actions for {d.device}">
		<DropdownMenu.Item onSelect={() => onsignout(d)}>
			<LogOut aria-hidden="true" />
			Sign out
		</DropdownMenu.Item>
	</RowActions>
{/snippet}

<DataTable
	{id}
	label="Devices"
	data={devices}
	{columns}
	rowId={(d) => String(d.id)}
	empty="No devices"
	sort={{ id: "used_at", desc: true }}
/>
