<!-- API tokens: for programs that manage the node. API keys, which are tokens too, are on the API platform's page. -->
<script lang="ts">
	import Plus from "@lucide/svelte/icons/plus"
	import Trash2 from "@lucide/svelte/icons/trash-2"
	import Choice from "#lib/components/Choice.svelte"
	import CopyButton from "#lib/components/CopyButton.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Badge } from "#lib/components/ui/badge/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { when } from "#lib/format.ts"
	import { roleLabel, SCOPES } from "#lib/labels.ts"
	import { api, FormError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Token } from "#lib/types.ts"

	const tokens = resource<Token[]>("/api/v1/tokens")
	let creating = $state(false)
	let removing = $state<Token | null>(null)
	let created = $state<{ secret: string } | null>(null)

	/** A token for managing the node, not an API key. */
	const manages = (token: Token) => token.scope !== "key"
	const expired = (token: Token) => token.expires_at !== null && new Date(token.expires_at).getTime() < Date.now()
	const managing = $derived(tokens.data?.filter(manages))

	const columns: Column<Token>[] = [
		{ id: "name", header: "Name", value: (token) => token.name, cell: nameCell, class: "font-medium" },
		{ id: "scope", header: "Can", value: (token) => roleLabel(token.scope), facet: {} },
		{ id: "expires", header: "Expires", value: (token) => token.expires_at ?? "", cell: expiresCell, searchable: false },
		{ id: "created_by", header: "Added by", value: (token) => token.created_by, facet: {}, hidden: true },
		{
			id: "created_at",
			header: "Added",
			value: (token) => token.created_at,
			cell: addedCell,
			searchable: false,
			hidden: true,
		},
		{ id: "actions", header: "Actions", cell: actionsCell, actions: true },
	]
</script>

{#snippet nameCell(token: Token)}
	<span class="flex items-center gap-2">
		{token.name}
		{#if expired(token)}<Badge variant="destructive">Expired</Badge>{/if}
	</span>
{/snippet}

{#snippet expiresCell(token: Token)}
	{token.expires_at ? `${expired(token) ? "Expired" : ""} ${when(token.expires_at)}`.trim() : "Never"}
{/snippet}

{#snippet addedCell(token: Token)}
	{when(token.created_at)}
{/snippet}

{#snippet actionsCell(token: Token)}
	<RowActions label="Actions for {token.name}">
		<DropdownMenu.Item variant="destructive" onSelect={() => (removing = token)}>
			<Trash2 aria-hidden="true" />
			Remove
		</DropdownMenu.Item>
	</RowActions>
{/snippet}

<Panel title="API tokens">
	{#snippet action()}
		<Button size="sm" variant="outline" onclick={() => (creating = true)}>
			<Plus aria-hidden="true" />
			Add
		</Button>
	{/snippet}
	<Muted>
		For programs that manage the node. A token can't manage people or other tokens. Keys for the apps' APIs are on the API
		platform's page.
	</Muted>
	<ErrorNote error={tokens.error} />
	{#if managing}
		<DataTable
			id="tokens"
			label="API tokens"
			data={managing}
			{columns}
			rowId={(token) => String(token.id)}
			empty="No tokens yet."
			sort={{ id: "name", desc: false }}
		/>
	{/if}

	<FormDialog
		bind:open={creating}
		title="Add an API token"
		submit="Add"
		action={async (form) => {
			const days = field(form, "expires_days").trim()
			const expires = days === "" ? 0 : Number(days)
			if (!Number.isInteger(expires) || expires < 0) throw new FormError("Days has to be a whole number.")
			const result = await api<{ secret: string }>("/api/v1/tokens", {
				method: "POST",
				body: {
					name: field(form, "name"),
					scope: field(form, "scope"),
					expires_days: expires,
					current_password: field(form, "current_password"),
				},
			})
			creating = false
			created = { secret: result.secret }
			await tokens.refresh()
		}}
	>
		<Field
			label="Name"
			name="name"
			hint="What it's for. Letters, numbers and . _ @ - only."
			autocomplete="off"
			autocapitalize="none"
			spellcheck={false}
			required
		/>
		<Choice name="scope" label="What it can do" options={SCOPES} value="viewer" />
		<Field
			label="Expires after (days)"
			name="expires_days"
			type="number"
			inputmode="numeric"
			min={1}
			max={36500}
			step={1}
			hint="Leave empty for no expiry."
		/>
		<CurrentPassword />
	</FormDialog>

	{#if removing}
		{@const token = removing}
		<FormDialog
			bind:open={() => true, (open) => !open && (removing = null)}
			title="Remove {token.name}?"
			description="Anything using this token stops working at once."
			submit="Remove"
			destructive
			action={async () => {
				await api(`/api/v1/tokens/${token.id}`, { method: "DELETE" })
				removing = null
				await tokens.refresh()
			}}
		/>
	{/if}

	{#if created}
		{@const secret = created.secret}
		<!-- An outside click doesn't close it: the token would be gone. Escape and Done do. -->
		<Dialog.Root open onOpenChange={(open) => !open && (created = null)}>
			<Dialog.Content showCloseButton={false} interactOutsideBehavior="ignore">
				<Dialog.Header>
					<Dialog.Title>Copy your token now</Dialog.Title>
					<Dialog.Description>You won't see this token again: the node keeps no copy it can show you.</Dialog.Description>
				</Dialog.Header>
				<code class="rounded-lg border bg-muted/50 p-3 font-mono text-sm break-all select-all">{secret}</code>
				<CopyButton text={secret} label="Copy token" />
				<Dialog.Footer>
					<Button onclick={() => (created = null)}>Done</Button>
				</Dialog.Footer>
			</Dialog.Content>
		</Dialog.Root>
	{/if}
</Panel>
