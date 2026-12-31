<!-- Models from services: the outside services an owner has added, each with its models, what it can have and its key,
     and which apps can use them. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import Switch from "#lib/components/ui/Switch.svelte"
	import Confirm from "#lib/components/Confirm.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { OUTSIDE } from "#lib/apps.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { App } from "#lib/types.ts"
	import ChooseModels from "./ChooseModels.svelte"
	import { dataWords, KINDS, removeWords, slug, type Outside, type Service } from "./outside.ts"
	import WhatItCanHave from "./WhatItCanHave.svelte"

	/** `adding`: the page's head asks for another service. */
	let { apps, adding = $bindable(false) }: { apps: App[]; adding?: boolean } = $props()

	const res = resource<Outside>(OUTSIDE)
	const outside = $derived(res.data)
	let error = $state<string | null>(null)
	let kind = $state("openrouter")
	let choosing = $state<Service | null>(null)
	let keying = $state<Service | null>(null)
	let sharing = $state<Service | null>(null)
	// Removing one asks first, in one plain dialog: its key goes with it.
	let removing = $state<Service | null>(null)
	let asking = $state(false)
	const removal = $derived(removing ? removeWords(removing) : null)

	async function remove() {
		if (removing) res.set(await api<Outside>(`/api/v1/outside/services/${removing.id}`, { method: "DELETE" }))
	}

	async function change(path: string, method: "PUT" | "DELETE", body?: unknown) {
		error = null
		try {
			res.set(await api<Outside>(path, { method, body }))
		} catch (failure) {
			error = plainError(failure)
		}
	}

	async function add(form: FormData) {
		const title = String(form.get("title") ?? "").trim()
		const id = kind === "custom" ? slug(title) : kind
		res.set(
			await api<Outside>(`/api/v1/outside/services/${id}`, {
				method: "PUT",
				body: { kind, title, base: form.get("base") ?? "", key: form.get("key") ?? "" },
			}),
		)
		adding = false
	}

	async function changeKey(form: FormData) {
		if (!keying) return
		res.set(
			await api<Outside>(`/api/v1/outside/services/${keying.id}`, {
				method: "PUT",
				body: { kind: keying.kind, title: keying.title, base: keying.base, key: form.get("key") ?? "" },
			}),
		)
		keying = null
	}

	// The apps that can use a model of their own choosing: those with a key of their own, and owners' keys.
	const users = $derived([
		...apps.filter((app) => app.key).map((app) => ({ name: app.name, title: app.title })),
		{ name: "ai-api", title: "Owners' API keys" },
	])
</script>

<Confirm bind:open={asking} title={removal?.title ?? ""} action="Remove" destructive onconfirm={remove}>{removal?.text ?? ""}</Confirm>

<div class="grid gap-4">
	<ErrorNote error={error ?? res.error} />
	{#if (outside?.providers.length ?? 0) > 0}
		<Section title="Services">
			<List>
				{#each outside?.providers ?? [] as service (service.id)}
					<ListRow name={service.title}>
						{#snippet sub()}
							{service.models.length === 1 ? "1 model" : `${service.models.length} models`}{service.has_key ? "" : " · No key"} · Can
							have: {dataWords(service.data)}
							{#if service.kind === "custom"}<code class="block font-mono break-all">{service.base}</code>{/if}
						{/snippet}
						{#snippet end()}
							<span class="flex items-center gap-1">
								<Button variant="outline" size="sm" onclick={() => (choosing = service)}>Models</Button>
								<RowActions label="More for {service.title}">
									<DropdownMenu.Item onSelect={() => (sharing = service)}>What it can have</DropdownMenu.Item>
									<DropdownMenu.Item onSelect={() => (keying = service)}>{service.has_key ? "Change key" : "Add a key"}</DropdownMenu.Item>
									<DropdownMenu.Item
											variant="destructive"
											onSelect={() => {
												removing = service
												asking = true
											}}>Remove</DropdownMenu.Item
										>
									</RowActions>
							</span>
						{/snippet}
					</ListRow>
				{/each}
			</List>
		</Section>
	{:else if outside}
		<Empty title="No services yet">What an app sends them leaves the node.</Empty>
	{/if}
	{#if outside && outside.providers.length > 0}
		{@const chosen = outside.apps}
		<Section title="Who can use them" note="What an app sends them leaves the node.">
			<List>
				{#each users as user (user.name)}
					<ListRow name={user.title}>
						{#snippet end()}
							<Switch
								checked={chosen.includes(user.name)}
								label="{user.title} can use them"
								onchange={(checked) =>
									change("/api/v1/outside/apps", "PUT", {
										apps: checked ? [...chosen, user.name] : chosen.filter((name) => name !== user.name),
									})}
							/>
						{/snippet}
					</ListRow>
				{/each}
			</List>
		</Section>
	{/if}
	<FormDialog bind:open={adding} title="Add a service" description="Its key stays on the node." submit="Add" action={add}>
		<Choice name="kind" label="Service" options={KINDS} bind:value={kind} />
		{#if kind === "custom"}
			<Field label="Name" name="title" required maxlength={60} />
			<Field label="Address" name="base" placeholder="https://example.com/v1" required />
		{/if}
		<Field label="API key" name="key" type="password" autocomplete="off" required={kind !== "custom"} />
	</FormDialog>
	<FormDialog
		bind:open={() => keying !== null, (open) => !open && (keying = null)}
		title="{keying?.title ?? ''} key"
		submit="Save"
		action={changeKey}
	>
		<Field label="API key" name="key" type="password" autocomplete="off" required />
	</FormDialog>
	{#if sharing}
		<WhatItCanHave
			service={sharing}
			onclose={() => (sharing = null)}
			onsaved={(saved) => {
				res.set(saved)
				sharing = null
			}}
		/>
	{/if}
	{#if choosing}
		<ChooseModels
			service={choosing}
			onclose={() => (choosing = null)}
			onsaved={(saved) => {
				res.set(saved)
				choosing = null
			}}
		/>
	{/if}
</div>
