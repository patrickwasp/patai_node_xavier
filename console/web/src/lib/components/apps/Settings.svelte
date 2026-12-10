<!-- A service's settings for the model it runs. Saving a change the service reads restarts it; one only the console
     uses doesn't. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { shown } from "#lib/apps.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import type { SettingValue, WorkloadStack } from "#lib/types.ts"
	import SettingControl from "./SettingControl.svelte"

	let { stack, onsaved }: { stack: WorkloadStack; onsaved: () => void } = $props()

	const values = $derived(stack.values)
	let draft = $state<Record<string, SettingValue>>({})
	let busy = $state(false)
	let error = $state<string | null>(null)
	// Another model has its own.
	const model = $derived(values?.model)
	$effect(() => {
		void model
		draft = {}
	})

	const changed = $derived(Object.keys(draft).length > 0)
	const restarts = $derived(stack.settings.some((setting) => setting.name in draft && setting.for !== "gateway"))
	const current = (name: string) => (name in draft ? draft[name] : (values?.values[name] as SettingValue))
	// Null puts back a setting's default, the model's own included.
	const asked = $derived(
		Object.fromEntries(
			Object.entries(draft).map(([name, value]) => [name, value === values?.defaults[name] ? null : value]),
		),
	)

	async function save(changes: Record<string, SettingValue>) {
		busy = true
		error = null
		try {
			await api(`/api/v1/workloads/${encodeURIComponent(stack.name)}/settings`, { method: "PUT", body: changes })
			draft = {}
			onsaved()
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}
</script>

{#if !values}
	<Muted>Not known yet.</Muted>
{:else}
	<div class="grid gap-4">
		{#if values.model}
			<Muted>For {stack.models.find((m) => m.name === values.model)?.title || values.model}.</Muted>
		{/if}
		<ul class="grid gap-4">
			{#each stack.settings as setting (setting.name)}
				{@const value = current(setting.name)}
				{@const fallback = values.defaults[setting.name]}
				<li class="grid gap-1">
					<SettingControl
						{setting}
						{value}
						limit={values.limits[setting.name]}
						disabled={busy}
						onchange={(next) => (draft = { ...draft, [setting.name]: next })}
					/>
					<p class="text-xs text-muted-foreground">
						{[setting.about, value !== fallback && `Default: ${shown(setting, fallback)}`].filter(Boolean).join(" ")}
					</p>
				</li>
			{/each}
		</ul>
		<ErrorNote {error} />
		<div class="flex flex-wrap items-center gap-2">
			<Button size="sm" disabled={busy || !changed} onclick={() => void save(asked)}>{busy ? "Saving…" : "Save"}</Button>
			{#if changed}<Button size="sm" variant="ghost" disabled={busy} onclick={() => (draft = {})}>Undo</Button>{/if}
			{#if values.changed.length > 0 && !changed}
				<Button
					size="sm"
					variant="outline"
					disabled={busy}
					onclick={() => void save(Object.fromEntries(values.changed.map((name) => [name, null])))}
				>
					Reset to defaults
				</Button>
			{/if}
			{#if restarts}<span class="text-xs text-muted-foreground">Saving restarts it.</span>{/if}
		</div>
	</div>
{/if}
