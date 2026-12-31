<!-- Tokens by day or month, as bars or as a table; the day under the pointer (today at first) read out above. -->
<script lang="ts">
	import { compact, number, type ChartData, type Show, type Split } from "#lib/usage.ts"
	import Bars from "./Bars.svelte"
	import { box } from "#lib/components/list/box.ts"
	import Patterns from "./Patterns.svelte"
	import Segmented from "#lib/components/list/Segmented.svelte"
	import Swatch from "./Swatch.svelte"

	let {
		data,
		monthly,
		show,
		onshow,
		split,
		onsplit,
	}: {
		data: ChartData
		monthly: boolean
		show: Show
		onshow: (show: Show) => void
		split?: Split
		onsplit?: (split: Split) => void
	} = $props()

	const uid = $props.id()
	const id = uid.replace(/[^a-zA-Z0-9]/g, "")
	// Today, or this month, at first. A chart of other buckets is a new chart.
	// svelte-ignore state_referenced_locally
	let focus = $state(data.buckets.length - 1)
	const unit = $derived(monthly ? "month" : "day")
	const several = $derived(data.series.length > 1)
	const values = $derived(data.values[focus] ?? [])
	const total = $derived(values.reduce((a, x) => a + x, 0))
	const newestFirst = $derived(data.buckets.map((bucket, i) => ({ bucket, values: data.values[i] })).reverse())
</script>

<section class={box}>
	<div class="flex flex-wrap items-center justify-between gap-2 px-4 pt-3">
		<h2 class="font-medium">Tokens by {unit}</h2>
		<div class="flex flex-wrap gap-1.5">
			{#if split && onsplit}
				<Segmented
					label="Split"
					size="sm"
					value={split}
					onchange={onsplit}
					options={[
						["app", "By app"],
						["who", "By person"],
					]}
				/>
			{/if}
			<Segmented
				label="Show"
				size="sm"
				value={show}
				onchange={onshow}
				options={[
					["chart", "Chart"],
					["table", "Table"],
				]}
			/>
		</div>
	</div>
	{#if show === "table"}
		<div class="mt-3 max-h-[340px] overflow-auto border-t">
			<table class="w-full border-collapse text-xs tabular-nums">
				<thead>
					<tr
						class="[&>th]:sticky [&>th]:top-0 [&>th]:bg-card [&>th]:px-4 [&>th]:py-2 [&>th]:text-right [&>th]:font-medium [&>th]:whitespace-nowrap [&>th]:text-muted-foreground [&>th:first-child]:text-left"
					>
						<th>{monthly ? "Month" : "Day"}</th>
						{#if several}
							{#each data.series as s (s.key)}<th>{s.name}</th>{/each}
						{/if}
						<th>Tokens</th>
					</tr>
				</thead>
				<tbody>
					{#each newestFirst as { bucket, values: v } (bucket.long)}
						<tr
							class="border-t [&>td]:px-4 [&>td]:py-2 [&>td]:text-right [&>td]:whitespace-nowrap [&>td:first-child]:text-left"
						>
							<td>{bucket.long}</td>
							{#if several}
								{#each v as x, i (i)}<td>{number(x)}</td>{/each}
							{/if}
							<td>{number(v.reduce((a, x) => a + x, 0))}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{:else}
		<div class="flex min-h-[30px] flex-wrap items-baseline gap-x-3.5 gap-y-1 px-4 pt-2 text-xs">
			<span class="text-muted-foreground">{data.buckets[focus]?.long}</span>
			<span class="font-semibold tabular-nums">{compact(total)} tokens</span>
		</div>
		<Bars {data} {focus} onfocus={(i) => (focus = i)} label="Tokens by {unit}" />
		{#if several}
			<div class="flex min-h-[30px] flex-wrap gap-x-3.5 gap-y-1 px-4 pt-1 pb-3 text-xs">
				<svg width="0" height="0" class="absolute" aria-hidden="true">
					<Patterns {id} />
				</svg>
				{#each data.series as s, i (s.key)}
					<span class="inline-flex items-center gap-1.5">
						<Swatch look={s.look} {id} />
						{s.name}{" "}<span class="text-muted-foreground tabular-nums">{compact(values[i] ?? 0)}</span>
					</span>
				{/each}
			</div>
		{:else}
			<div class="h-3"></div>
		{/if}
	{/if}
</section>
