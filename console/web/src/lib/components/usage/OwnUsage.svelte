<!-- A person's own AI use, today or in the last 30 days, by app and model. A change of period keeps the numbers shown
     until the next ones are in. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { need, resource } from "#lib/state/cache.svelte.ts"
	import type { UsageAnswer } from "#lib/types.ts"
	import { appItems, chartOf, compact, dollars, modelItems, number, tokensOf, type Show } from "#lib/usage.ts"
	import Empty from "#lib/components/list/Empty.svelte"
	import { all, ownPaths, type Span } from "./paths.ts"
	import Section from "#lib/components/list/Section.svelte"
	import Segmented from "#lib/components/list/Segmented.svelte"
	import TokenChart from "./TokenChart.svelte"
	import Totals from "./Totals.svelte"
	import UsageList from "./UsageList.svelte"
	import ZoneNote from "./ZoneNote.svelte"

	/** The chart as bars or as a table, as it was chosen on this page. */
	let show = $state<Show>("chart")
	/** The period chosen, and the one whose numbers are on show. */
	let span = $state<Span>("30")
	let shown = $state<Span>("30")
	async function choose(next: Span) {
		span = next
		await need(...all(ownPaths(next)))
		if (span === next) shown = next
	}

	const paths = $derived(ownPaths(shown))
	const list = $derived(resource<UsageAnswer>(paths.list))
	const chart = $derived(paths.chart === null ? null : resource<UsageAnswer>(paths.chart))
	const cells = $derived.by((): [string, string][] => {
		const total = list.data?.total
		if (!total) return []
		return [
			["Requests", number(total.requests)],
			["Tokens", compact(tokensOf(total))],
			...(total.images ? [["Images", number(total.images)] as [string, string]] : []),
			...(dollars(total) ? [["Outside models", dollars(total)] as [string, string]] : []),
		]
	})
</script>

{#if list.error}
	<ErrorNote error={list.error} />
{:else if list.data && (shown === "1" || chart?.data)}
	{@const { total, rows, zone } = list.data}
	<section class="grid gap-3">
		<div class="flex flex-wrap items-center justify-between gap-3">
			<h2 class="text-base font-semibold">Your AI use</h2>
			<Segmented
				label="Period"
				value={span}
				onchange={choose}
				options={[
					["1", "Today"],
					["30", "30 days"],
				]}
			/>
		</div>
		{#if total.requests === 0}
			<Empty title={shown === "1" ? "No AI use today." : "No AI use in the last 30 days."}>
				Answers from the phone's own model aren't counted.
			</Empty>
		{:else}
			<Totals {total} cost={false} {cells} />
			{#if shown === "30" && chart?.data}
				{@const data = chart.data}
				{#key data.to}
					<TokenChart data={chartOf(data, false, null)} monthly={false} {show} onshow={(next) => (show = next)} />
				{/key}
			{/if}
			<Section title="Apps"><UsageList items={appItems(rows, false)} /></Section>
			<Section title="Models"><UsageList items={modelItems(rows, false)} /></Section>
			<ZoneNote {zone} />
		{/if}
	</section>
{/if}
