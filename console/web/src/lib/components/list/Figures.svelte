<!-- Figures in one box, as Usage's totals are: a small label, a large figure and a quiet line under it, each cell. A
     level colours the line, with its icon. One
     row of them on a desktop, two to a row on a phone. -->
<script module lang="ts">
	import type { Level } from "#lib/needs.ts"

	/** Its label, the figure, the line under it, and how that line is coloured. */
	export type Figure = [string, string, string?, Level?]
</script>

<script lang="ts">
	import { box } from "#lib/components/list/box.ts"
	import StateText from "#lib/components/list/StateText.svelte"
	import { totalsGrid } from "#lib/usage.ts"
	import { cn } from "#lib/utils.ts"

	let { cells }: { cells: Figure[] } = $props()
	const layout = $derived(totalsGrid(cells.length))
</script>

<div class={cn(box, "grid", layout.grid)}>
	{#each cells as [label, value, sub, level], i (label)}
		<div class={cn("grid min-w-0 content-start gap-0.5 px-4 py-3", layout.cell(i))}>
			<span class="text-xs text-muted-foreground">{label}</span>
			<span class="text-lg wrap-anywhere leading-snug font-semibold tracking-tight tabular-nums md:text-xl">{value}</span>
			{#if sub}
				<span class="text-[0.75rem] text-muted-foreground tabular-nums">
					{#if level}<StateText {level} text={sub} />{:else}{sub}{/if}
				</span>
			{/if}
		</div>
	{/each}
</div>
