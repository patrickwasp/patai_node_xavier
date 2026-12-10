<!-- An app's API keys, those that reach its APIs: made with limits, shown once, revoked at once. -->
<script lang="ts">
	import Pencil from "@lucide/svelte/icons/pencil"
	import Plus from "@lucide/svelte/icons/plus"
	import Trash2 from "@lucide/svelte/icons/trash-2"
	import { onMount } from "svelte"
	import CopyButton from "#lib/components/CopyButton.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Badge } from "#lib/components/ui/badge/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { expired, KEYS, keysOf, limitWords, MB } from "#lib/apps.ts"
	import { when } from "#lib/format.ts"
	import { api, FormError } from "#lib/state/api.ts"
	import { need, resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { APIKey, App, KeyLimits } from "#lib/types.ts"
	import LimitFields from "./LimitFields.svelte"

	let { app }: { app: App } = $props()

	// The page brings them; one kept a while is asked again when the tab opens, and the new answer taken in place.
	const keys = resource<APIKey[]>(KEYS)
	onMount(() => void need(KEYS))
	let creating = $state(false)
	let editing = $state<APIKey | null>(null)
	let removing = $state<APIKey | null>(null)
	let created = $state<string | null>(null)

	/** A whole number from a form field, with empty as 0, which is no limit. */
	function count(form: FormData, name: string, label: string): number {
		const text = field(form, name).trim()
		const value = text === "" ? 0 : Number(text)
		if (!Number.isFinite(value) || value < 0) throw new FormError(`${label} has to be a number, or empty for no limit.`)
		return value
	}

	function readLimits(form: FormData): KeyLimits {
		const apis = app.apis.map((item) => item.name).filter((name) => form.get(`api-${name}`) === "on")
		return {
			// All of them is the same as none: every API, including any to come.
			apis: apis.length === app.apis.length ? [] : apis,
			max_concurrent: Math.round(count(form, "max_concurrent", "Requests at once")),
			max_body: Math.round(count(form, "max_body", "Largest request") * MB),
			tokens_per_day: Math.round(count(form, "tokens_per_day", "Tokens a day")),
			images_per_day: Math.round(count(form, "images_per_day", "Images a day")),
		}
	}

	const noneChosen = (form: FormData) => app.apis.every((item) => form.get(`api-${item.name}`) !== "on")

	async function create(form: FormData) {
		const days = field(form, "expires_days").trim()
		const expires = days === "" ? 0 : Number(days)
		if (!Number.isInteger(expires) || expires < 0) throw new FormError("Days has to be a whole number.")
		const limits = readLimits(form)
		if (noneChosen(form)) throw new FormError("Choose at least one API.")
		const result = await api<{ secret: string }>(KEYS, {
			method: "POST",
			body: { name: field(form, "name"), limits, expires_days: expires, current_password: field(form, "current_password") },
		})
		creating = false
		created = result.secret
		await keys.refresh()
	}

	async function saveLimits(key: APIKey, form: FormData) {
		if (noneChosen(form)) throw new FormError("Choose at least one API.")
		await api(`/api/v1/keys/${key.id}/limits`, { method: "PUT", body: readLimits(form) })
		editing = null
		await keys.refresh()
	}

	async function remove(key: APIKey) {
		await api(`/api/v1/keys/${key.id}`, { method: "DELETE" })
		removing = null
		await keys.refresh()
	}

	const apiTitle = (name: string) => app.apis.find((item) => item.name === name)?.title ?? name
	const columns: Column<APIKey>[] = $derived([
		{ id: "name", header: "Name", value: (key) => key.name, cell: nameCell, class: "font-medium" },
		{
			id: "apis",
			header: "APIs",
			value: (key) => (key.limits.apis.length > 0 ? key.limits.apis.map(apiTitle).join(", ") : "Every API"),
			class: "whitespace-normal",
		},
		{
			id: "limits",
			header: "Limits",
			value: (key) => limitWords(key.limits),
			class: "text-xs text-muted-foreground whitespace-normal",
		},
		{ id: "requests", header: "Requests today", value: (key) => key.today?.requests ?? 0, numeric: true, cell: requestsCell },
		{
			id: "tokens",
			header: "Tokens today",
			value: (key) => (key.today ? key.today.input_tokens + key.today.output_tokens : 0),
			numeric: true,
			cell: tokensCell,
			hidden: true,
		},
		{ id: "expires", header: "Expires", value: (key) => key.expires_at ?? "", searchable: false, cell: expiresCell },
		{
			id: "created_at",
			header: "Added",
			value: (key) => key.created_at,
			searchable: false,
			cell: addedCell,
			hidden: true,
		},
		{ id: "actions", header: "Actions", actions: true, cell: actionsCell },
	])
</script>

{#snippet nameCell(key: APIKey)}
	<span class="flex items-center gap-2"
		>{key.name}{#if expired(key)}<Badge variant="destructive">Expired</Badge>{/if}</span
	>
{/snippet}
{#snippet requestsCell(key: APIKey)}{(key.today?.requests ?? 0).toLocaleString()}{/snippet}
{#snippet tokensCell(key: APIKey)}{(key.today ? key.today.input_tokens + key.today.output_tokens : 0).toLocaleString()}{/snippet}
{#snippet expiresCell(key: APIKey)}{key.expires_at
		? `${expired(key) ? "Expired" : ""} ${when(key.expires_at)}`.trim()
		: "Never"}{/snippet}
{#snippet addedCell(key: APIKey)}{when(key.created_at)}{/snippet}
{#snippet actionsCell(key: APIKey)}
	<RowActions label="Actions for {key.name}">
		<DropdownMenu.Item onSelect={() => (editing = key)}><Pencil aria-hidden="true" />Change limits</DropdownMenu.Item>
		<DropdownMenu.Item variant="destructive" onSelect={() => (removing = key)}><Trash2 aria-hidden="true" />Remove</DropdownMenu.Item>
	</RowActions>
{/snippet}

<div class="flex justify-end">
	<Button size="sm" variant="outline" onclick={() => (creating = true)}><Plus aria-hidden="true" />Add a key</Button>
</div>
<ErrorNote error={keys.error} />
{#if keys.data}
	<DataTable
		id="api-keys"
		label="API keys"
		data={keysOf(app, keys.data)}
		{columns}
		rowId={(key) => String(key.id)}
		empty="No keys yet."
		sort={{ id: "name", desc: false }}
	/>
{/if}

<FormDialog bind:open={creating} title="Add an API key" submit="Add" action={create}>
	<Field
		label="Name"
		name="name"
		hint="What uses it. Letters, numbers and . _ @ - only."
		autocomplete="off"
		autocapitalize="none"
		spellcheck={false}
		required
	/>
	<LimitFields {app} />
	<Field
		label="Expires after (days)"
		name="expires_days"
		type="number"
		inputmode="numeric"
		min={1}
		max={3650}
		step={1}
		hint="Leave empty for no expiry."
	/>
	<CurrentPassword />
</FormDialog>

{#if editing}
	{@const key = editing}
	<FormDialog
		bind:open={() => true, (open) => !open && (editing = null)}
		title="{key.name}'s limits"
		submit="Save"
		action={(form) => saveLimits(key, form)}
	>
		<LimitFields {app} limits={key.limits} />
	</FormDialog>
{/if}

{#if removing}
	{@const key = removing}
	<FormDialog
		bind:open={() => true, (open) => !open && (removing = null)}
		title="Remove {key.name}?"
		description="Anything using it stops working at once. Its usage stays in the log."
		submit="Remove"
		destructive
		action={() => remove(key)}
	/>
{/if}

{#if created}
	{@const secret = created}
	<Dialog.Root bind:open={() => true, (open) => !open && (created = null)}>
		<!-- Only Done or Escape closes it: a click beside it might lose the key. -->
		<Dialog.Content showCloseButton={false} interactOutsideBehavior="ignore">
			<Dialog.Header>
				<Dialog.Title>Copy the key now</Dialog.Title>
				<Dialog.Description>It isn't shown again: the node keeps only its hash.</Dialog.Description>
			</Dialog.Header>
			<code class="rounded-lg border bg-muted/50 p-3 font-mono text-sm break-all select-all">{secret}</code>
			<CopyButton text={secret} label="Copy key" />
			<Dialog.Footer>
				<Button onclick={() => (created = null)}>Done</Button>
			</Dialog.Footer>
		</Dialog.Content>
	</Dialog.Root>
{/if}
