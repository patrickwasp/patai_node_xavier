<!-- The totals: requests, tokens, images, and outside models' cost or local models' time. -->
<script lang="ts">
	import type { UsageRow } from "#lib/types.ts"
	import { compact, dollars, hours, number, tokensOf } from "#lib/usage.ts"
	import { cn } from "#lib/utils.ts"
	import { box } from "./box.ts"

	let { total, cost, cells }: { total: UsageRow; cost: boolean; cells?: [string, string, string?][] } = $props()

	const shown = $derived<[string, string, string?][]>(
		cells ?? [
			["Requests", number(total.requests), total.errors ? `${number(total.errors)} failed` : "None failed"],
			["Tokens", compact(tokensOf(total)), `${compact(total.input_tokens)} in · ${compact(total.output_tokens)} out`],
			["Images", number(total.images), total.images ? "On the node" : ""],
			cost
				? ["Outside models", dollars(total) || "US$0.00", total.cost_unknown ? "Some have no price" : "What the services bill"]
				: ["Model time", hours(total.model_ms), "Local models"],
		],
	)
	const three = $derived(shown.length === 3)
</script>

<div class={cn(box, "grid", three ? "grid-cols-3" : "grid-cols-2 md:grid-cols-4")}>
	{#each shown as [label, value, sub], i (label)}
		<div
			class={cn(
				"grid min-w-0 content-start gap-0.5 px-4 py-3",
				i > 0 && (three ? "border-l" : ""),
				!three && i === 1 && "border-l",
				!three && i === 2 && "border-t md:border-t-0 md:border-l",
				!three && i === 3 && "border-t border-l md:border-t-0",
			)}
		>
			<span class="text-xs text-muted-foreground">{label}</span>
			<span class="text-lg leading-snug font-semibold tracking-tight tabular-nums md:text-xl">{value}</span>
			{#if sub}<span class="text-[0.75rem] text-muted-foreground tabular-nums">{sub}</span>{/if}
		</div>
	{/each}
</div>
