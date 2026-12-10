<!-- The SSH keys that can sign in as admin. The list follows the node's own (the ssh-keys event). -->
<script lang="ts">
	import Plus from "@lucide/svelte/icons/plus"
	import Trash2 from "@lucide/svelte/icons/trash-2"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { SshKey } from "#lib/types.ts"

	const keys = resource<SshKey[]>("/api/v1/ssh-keys")
	let adding = $state(false)
	let removing = $state<SshKey | null>(null)

	const columns: Column<SshKey>[] = [
		{ id: "name", header: "Name", value: (key) => key.comment || key.type, class: "font-medium" },
		{ id: "type", header: "Type", value: (key) => key.type, facet: {}, class: "font-mono text-xs" },
		{ id: "fingerprint", header: "Fingerprint", value: (key) => key.fingerprint, class: "font-mono text-xs text-muted-foreground" },
		{ id: "actions", header: "Actions", cell: actionsCell, actions: true },
	]
</script>

{#snippet actionsCell(key: SshKey)}
	<RowActions label="Actions for {key.comment || key.fingerprint}">
		<DropdownMenu.Item variant="destructive" onSelect={() => (removing = key)}>
			<Trash2 aria-hidden="true" />
			Remove
		</DropdownMenu.Item>
	</RowActions>
{/snippet}

<Panel title="SSH keys">
	{#snippet action()}
		<Button size="sm" variant="outline" onclick={() => (adding = true)}>
			<Plus aria-hidden="true" />
			Add
		</Button>
	{/snippet}
	<Muted>
		Each key can sign in as <code class="font-mono">admin</code>, which has full control of the node. Without a key, a
		forgotten password and no recovery codes can mean reflashing it.
	</Muted>
	<ErrorNote error={keys.error} />
	{#if keys.data}
		<DataTable
			id="ssh-keys"
			label="SSH keys"
			data={keys.data}
			{columns}
			rowId={(key) => key.id}
			empty="No keys yet."
			sort={{ id: "name", desc: false }}
		/>
	{/if}

	<FormDialog
		bind:open={adding}
		title="Add an SSH key"
		submit="Add"
		action={async (form) => {
			await api("/api/v1/ssh-keys", {
				method: "POST",
				body: { key: field(form, "key"), current_password: field(form, "current_password") },
			})
			adding = false
			await keys.refresh()
		}}
	>
		<Field
			label="Public key"
			name="key"
			hint="One line, usually from a file ending in .pub. It starts with something like ssh-ed25519."
			autocomplete="off"
			autocapitalize="none"
			spellcheck={false}
			class="font-mono"
			required
		/>
		<CurrentPassword />
	</FormDialog>

	{#if removing}
		{@const key = removing}
		<FormDialog
			bind:open={() => true, (open) => !open && (removing = null)}
			title="Remove {key.comment || 'this key'}?"
			description="Anyone using this key won't be able to sign in any more. A session already open stays open until it ends."
			submit="Remove"
			destructive
			action={async () => {
				await api(`/api/v1/ssh-keys/${key.id}`, { method: "DELETE" })
				removing = null
				await keys.refresh()
			}}
		/>
	{/if}
</Panel>
