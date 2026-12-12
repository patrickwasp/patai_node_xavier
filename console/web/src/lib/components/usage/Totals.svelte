<!-- The totals: requests, tokens, images, and outside models' cost or local models' time. -->
<script lang="ts">
	import type { UsageRow } from "#lib/types.ts"
	import Figures from "#lib/components/list/Figures.svelte"
	import { compact, dollars, hours, number, tokensOf } from "#lib/usage.ts"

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
</script>

<Figures cells={shown} />
