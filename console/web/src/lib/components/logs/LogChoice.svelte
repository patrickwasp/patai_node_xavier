<!-- A native select with a label, for the Logs page's choices. -->
<script lang="ts">
	import { Label } from "#lib/components/ui/label/index.ts"
	import Select from "#lib/components/ui/Select.svelte"

	let {
		label,
		value,
		onchange,
		options,
		disabled = false,
	}: {
		label: string
		value: string
		onchange: (value: string) => void
		options: { value: string; label: string }[]
		disabled?: boolean
	} = $props()
	const id = $props.id()
</script>

<div class="grid min-w-0 gap-1.5">
	<Label for={id}>{label}</Label>
	<Select
		{id}
		bind:value={() => value, (next) => onchange(next)}
		{disabled}
	>
		{#each options as option}
			<option value={option.value}>{option.label}</option>
		{/each}
	</Select>
</div>
