<!-- What a service may have: Like this node, for a server of the owner's, or the kinds each person can turn on. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { api } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import { DATA_KINDS, type Outside, type Service } from "./outside.ts"

	let {
		service,
		onclose,
		onsaved,
	}: { service: Service; onclose: () => void; onsaved: (saved: Outside) => void } = $props()

	// What it has now, to begin with.
	// svelte-ignore state_referenced_locally
	let level = $state(service.data === "node" ? "node" : "chosen")
	// svelte-ignore state_referenced_locally
	let kinds = $state<string[]>(service.data === "node" ? [] : service.data)

	async function save(form: FormData) {
		onsaved(
			await api<Outside>(`/api/v1/outside/services/${service.id}/data`, {
				method: "PUT",
				body: level === "node" ? { data: "node", current_password: field(form, "current_password") } : { data: kinds },
			}),
		)
	}
</script>

<FormDialog
	bind:open={() => true, (open) => !open && onclose()}
	title="What {service.title} can have"
	description="Each person turns on what they want sent, from what you allow."
	submit="Save"
	action={save}
>
	{#if service.kind === "custom"}
		<Choice
			name="level"
			label="Level"
			bind:value={level}
			options={[
				{
					value: "chosen",
					label: "Chosen data",
					hint: "The chat, and what each person allows from below.",
				},
				{
					value: "node",
					label: "Like this node",
					hint: "Everything a person uses patai for on this node can go to this server. Choose it only for a server you run.",
				},
			]}
		/>
	{/if}
	{#if level === "chosen"}
		<fieldset class="grid gap-2">
			<legend class="mb-1 text-sm font-medium">Each person can allow</legend>
			{#each DATA_KINDS as kind (kind.value)}
				<label class="flex items-start gap-2 text-sm">
					<Checkbox
						class="mt-0.5"
						bind:checked={
							() => kinds.includes(kind.value),
							(checked) => (kinds = checked ? [...kinds, kind.value] : kinds.filter((one) => one !== kind.value))
						}
					/>
					<span class="grid">
						<span>{kind.label}</span>
						<span class="text-muted-foreground">{kind.hint}</span>
					</span>
				</label>
			{/each}
			{#if kinds.length === 0}<Muted>None: only the chat.</Muted>{/if}
		</fieldset>
	{/if}
	{#if level === "node"}<CurrentPassword />{/if}
</FormDialog>
