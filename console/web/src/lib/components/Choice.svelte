<!-- One of a few options, each with a line saying what it means. -->
<script lang="ts">
	import { Label } from "#lib/components/ui/label/index.ts"
	import * as RadioGroup from "#lib/components/ui/radio-group/index.ts"

	let {
		name,
		options,
		value = $bindable(),
		label,
		onchange,
	}: {
		name: string
		options: { value: string; label: string; hint: string }[]
		value: string
		label: string
		onchange?: (value: string) => void
	} = $props()
</script>

<div class="grid gap-1.5">
	<p id="{name}-label" class="text-sm font-medium">{label}</p>
	<RadioGroup.Root {name} bind:value aria-labelledby="{name}-label" onValueChange={(next) => onchange?.(next)}>
		{#each options as option (option.value)}
			<Label class="items-start gap-3 rounded-lg border p-3 font-normal has-data-checked:border-ring">
				<RadioGroup.Item value={option.value} class="mt-0.5" />
				<span class="grid gap-1">
					<span class="font-medium">{option.label}</span>
					<span class="leading-snug text-muted-foreground">{option.hint}</span>
				</span>
			</Label>
		{/each}
	</RadioGroup.Root>
</div>
