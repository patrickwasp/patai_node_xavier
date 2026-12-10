<!-- A menu of a column's values, each with how many rows have it, to show only those chosen. -->
<script lang="ts">
	import ListFilter from "@lucide/svelte/icons/list-filter"
	import { Badge } from "#lib/components/ui/badge/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"

	let {
		title,
		values,
		label = (value: string) => value,
		chosen = $bindable([]),
	}: { title: string; values: string[]; label?: (value: string) => string; chosen: string[] } = $props()

	const counts = $derived.by(() => {
		const tally = new Map<string, number>()
		for (const value of values) tally.set(value, (tally.get(value) ?? 0) + 1)
		return [...tally.entries()].sort(([a], [b]) => label(a).localeCompare(label(b)))
	})
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button {...props} size="sm" variant="outline" class="border-dashed">
				<ListFilter aria-hidden="true" />
				{title}
				{#if chosen.length > 0}
					<Badge variant="secondary" class="rounded-sm px-1 font-normal">
						{chosen.length === 1 ? label(chosen[0]) : `${chosen.length} chosen`}
					</Badge>
				{/if}
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content class="w-auto min-w-48">
		<DropdownMenu.Group>
			<DropdownMenu.Label>{title}</DropdownMenu.Label>
			{#each counts as [value, count] (value)}
				<DropdownMenu.CheckboxItem
					checked={chosen.includes(value)}
					closeOnSelect={false}
					onCheckedChange={(on) => (chosen = on ? [...chosen, value] : chosen.filter((other) => other !== value))}
				>
					<span class="flex-1">{label(value)}</span>
					<span class="ml-6 font-mono text-xs text-muted-foreground tabular-nums">{count}</span>
				</DropdownMenu.CheckboxItem>
			{/each}
		</DropdownMenu.Group>
		{#if chosen.length > 0}
			<DropdownMenu.Separator />
			<DropdownMenu.Item onSelect={() => (chosen = [])}>Clear</DropdownMenu.Item>
		{/if}
	</DropdownMenu.Content>
</DropdownMenu.Root>
