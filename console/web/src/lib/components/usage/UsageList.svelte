<!-- Rows of use: a name and what it is, then its figure and cost; each a link to its own page where it has one. -->
<script lang="ts">
	import ChevronRight from "@lucide/svelte/icons/chevron-right"
	import { dollars, figure, weight, type Item } from "#lib/usage.ts"
	import { cn } from "#lib/utils.ts"
	import { box, rowOpens } from "#lib/components/list/box.ts"

	let { items, share = false }: { items: Item[]; share?: boolean } = $props()
	const top = $derived(Math.max(1, ...items.map((item) => (item.row ? weight(item.row) : 0))))
</script>

{#snippet inner(item: Item)}
	<span class="grid min-w-0">
		<span class="wrap-anywhere">{item.name}</span>
		{#if item.sub}<span class="text-xs text-muted-foreground">{item.sub}</span>{/if}
		{#if share && item.row}
			<span class="mt-1.5 h-[3px] overflow-hidden rounded-sm bg-muted">
				<span
					class="block h-full bg-[var(--ink-tertiary)]"
					style="width: {Math.max(2, (weight(item.row) / top) * 100).toFixed(1)}%"
				></span>
			</span>
		{/if}
	</span>
	{#if item.row}
		<span class="grid justify-items-end whitespace-nowrap tabular-nums">
			<span>{figure(item.row)}</span>
			<span class="text-xs text-muted-foreground">{item.second ?? dollars(item.row)}</span>
		</span>
	{:else}
		<span class="text-muted-foreground">No use</span>
	{/if}
	{#if item.href}<ChevronRight aria-hidden="true" class="size-4 text-[var(--rule)]" />{/if}
{/snippet}

<div class={box}>
	{#each items as item (item.key)}
		{@const look = cn(
			"grid min-h-14 items-center gap-3 border-t px-4 py-2 first:border-t-0",
			item.href ? cn(rowOpens, "grid-cols-[minmax(0,1fr)_auto_1rem]") : "grid-cols-[minmax(0,1fr)_auto]",
			!item.row && "text-muted-foreground",
		)}
		{#if item.href}
			<a href={item.href} class={look}>{@render inner(item)}</a>
		{:else}
			<div class={look}>{@render inner(item)}</div>
		{/if}
	{/each}
</div>
