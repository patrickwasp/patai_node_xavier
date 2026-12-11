<!-- Models from services: the outside services an owner has added, each with its models, what it can have and its key,
     and which apps can use them. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Switch from "#lib/components/ui/Switch.svelte"
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { OUTSIDE } from "#lib/apps.ts"
	import { ask, closed, dismiss, failed, type Confirm } from "#lib/confirm.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { App } from "#lib/types.ts"
	import ChooseModels from "./ChooseModels.svelte"
	import { dataWords, KINDS, removeWords, slug, type Outside, type Service } from "./outside.ts"
	import WhatItCanHave from "./WhatItCanHave.svelte"

	let { apps }: { apps: App[] } = $props()

	const res = resource<Outside>(OUTSIDE)
	const outside = $derived(res.data)
	let error = $state<string | null>(null)
	let adding = $state(false)
	let kind = $state("openrouter")
	let choosing = $state<Service | null>(null)
	let keying = $state<Service | null>(null)
	let sharing = $state<Service | null>(null)
	// Removing one asks first, in one plain dialog: its key goes with it.
	let removing = $state<Confirm<Service>>(closed)
	const removal = $derived(removing.about ? removeWords(removing.about) : null)

	async function remove() {
		const service = removing.about
		if (!service) return
		removing = { ...removing, error: null }
		try {
			res.set(await api<Outside>(`/api/v1/outside/services/${service.id}`, { method: "DELETE" }))
			removing = dismiss(removing)
		} catch (failure) {
			removing = failed(removing, plainError(failure))
		}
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

<AlertDialog.Root
	bind:open={
		() => removing.open,
		(o) => {
			if (!o) removing = dismiss(removing)
		}
	}
>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{removal?.title}</AlertDialog.Title>
			{#if removal?.text}<AlertDialog.Description>{removal.text}</AlertDialog.Description>{/if}
		</AlertDialog.Header>
		<ErrorNote error={removing.error} />
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action variant="destructive" onclick={remove}>Remove</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>

<div class="grid gap-4">
	<ErrorNote error={error ?? res.error} />
	{#if (outside?.providers.length ?? 0) > 0}
		<Section title="Services">
			<List>
				{#each outside?.providers ?? [] as service (service.id)}
					<div class="grid gap-3 border-t px-4 py-3 first:border-t-0">
						<div class="grid min-w-0">
							<span class="truncate">{service.title}</span>
							<span class="text-xs text-muted-foreground"
								>{service.models.length === 1 ? "1 model" : `${service.models.length} models`}{service.has_key ? "" : " · No key"} · Can
								have: {dataWords(service.data)}</span
							>
							{#if service.kind === "custom"}<code class="font-mono text-xs break-all text-muted-foreground">{service.base}</code>{/if}
						</div>
						<div class="flex flex-wrap gap-2">
							<Button size="sm" variant="outline" onclick={() => (choosing = service)}>Choose models</Button>
							<Button size="sm" variant="outline" onclick={() => (sharing = service)}>What it can have</Button>
							<Button size="sm" variant="outline" onclick={() => (keying = service)}>{service.has_key ? "Change key" : "Add a key"}</Button>
							<Button size="sm" variant="ghost" onclick={() => (removing = ask(service))}>Remove</Button>
						</div>
					</div>
				{/each}
			</List>
		</Section>
	{/if}
	<div><Button variant="outline" onclick={() => (adding = true)}>Add a service</Button></div>
	{#if outside && outside.providers.length > 0}
		{@const chosen = outside.apps}
		<Section title="Who can use them">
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
	<p class="px-1 text-sm text-muted-foreground">What an app sends them leaves the node.</p>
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
