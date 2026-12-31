<!-- A service's night model: another of its models, run for some hours each night and changed back after
     (docs/apps.md, At night). -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { Label } from "#lib/components/ui/label/index.ts"
	import Select from "#lib/components/ui/Select.svelte"
	import { browserZone } from "#lib/backups.ts"
	import { when } from "#lib/format.ts"
	import { api } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { NightModel, WorkloadStack } from "#lib/types.ts"

	let {
		stack,
		night,
		disabled = false,
		onchange,
	}: { stack: WorkloadStack; night: NightModel | null; disabled?: boolean; onchange: () => void } = $props()
	let editing = $state(false)

	const here = $derived(stack.models.filter((model) => model.here))
	const titled = (name: string) => stack.models.find((model) => model.name === name)?.title || name
	const now = $derived.by(() => {
		if (!night) return null
		switch (night.state) {
			case "on":
				return `Running until ${night.to}`
			case "switching":
				return "Changing once nothing is being answered"
			case "skipped":
				return night.why ? `Not tonight: ${night.why}` : "Not tonight"
			default:
				return null
		}
	})
</script>

<Section id="night" title="At night">
	<List>
		<ListRow
			name={night ? titled(night.model) : "Off"}
			sub={night
				? `${night.from} to ${night.to} · ${now ?? `Next ${when(night.start)}`}`
				: here.length < 2
					? "Download a second model first"
					: "Another model for some hours each night"}
			disabled={disabled || here.length < 2}
			onclick={() => (editing = true)}
		/>
	</List>
</Section>
<FormDialog
	bind:open={editing}
	title="At night"
	submit="Save"
	action={async (form) => {
		const model = field(form, "model")
		await api(`/api/v1/workloads/${encodeURIComponent(stack.name)}/night`, {
			method: "PUT",
			body: model
				? { model, from: field(form, "from"), to: field(form, "to"), zone: field(form, "zone") }
				: { model: "" },
		})
		editing = false
		onchange()
	}}
>
	<div class="grid gap-1.5">
		<Label for="night-model">Model</Label>
		<Select id="night-model" name="model" value={night?.model ?? ""}>
			<option value="">Off</option>
			{#each here as model (model.name)}
				<option value={model.name}>{model.title || model.name}</option>
			{/each}
		</Select>
	</div>
	<div class="grid grid-cols-2 gap-4">
		<Field label="From" name="from" type="time" value={night?.from ?? "01:00"} required />
		<Field label="To" name="to" type="time" value={night?.to ?? "07:00"} required />
	</div>
	<Field
		label="Time zone"
		name="zone"
		value={night?.zone ?? browserZone()}
		autocomplete="off"
		spellcheck={false}
		required
	/>
	<Muted>For every app that uses {stack.title}. It changes when nothing is being answered, and back after.</Muted>
</FormDialog>
