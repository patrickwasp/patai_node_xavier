<!-- Figures in one box, as Usage's totals are: a small label, a large figure and a quiet line under it, each cell. One
     row of them on a desktop, two to a row on a phone when there are four. -->
<script lang="ts">
	import { box } from "#lib/components/list/box.ts"
	import { totalsGrid } from "#lib/usage.ts"
	import { cn } from "#lib/utils.ts"

	let { cells }: { cells: [string, string, string?][] } = $props()
	const layout = $derived(totalsGrid(cells.length))
</script>

<div class={cn(box, "grid", layout.grid)}>
	{#each cells as [label, value, sub], i (label)}
		<div class={cn("grid min-w-0 content-start gap-0.5 px-4 py-3", layout.cell(i))}>
			<span class="text-xs text-muted-foreground">{label}</span>
			<span class="truncate text-lg leading-snug font-semibold tracking-tight tabular-nums md:text-xl">{value}</span>
			{#if sub}<span class="text-[0.75rem] text-muted-foreground tabular-nums">{sub}</span>{/if}
		</div>
	{/each}
</div>
