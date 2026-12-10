<!-- A native select with a label, for the Logs page's choices. -->
<script lang="ts">
	import { Label } from "#lib/components/ui/label/index.ts"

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
	<select
		{id}
		bind:value={() => value, (next) => onchange(next)}
		{disabled}
		class="h-8 w-full min-w-0 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 dark:bg-input/30"
	>
		{#each options as option}
			<option value={option.value}>{option.label}</option>
		{/each}
	</select>
</div>
