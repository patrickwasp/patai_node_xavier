<!-- The console's Usage page: totals, tokens by day, and the busiest apps, people and models. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { Person, UsageAnswer } from "#lib/types.ts"
	import {
		chartOf,
		groupBy,
		modelItems,
		PERIOD_WORDS,
		plural,
		rolesOf,
		splitBy,
		whoItems,
		type Item,
	} from "#lib/usage.ts"
	import Controls from "./Controls.svelte"
	import Empty from "./Empty.svelte"
	import { overviewPaths } from "./paths.ts"
	import Segmented from "./Segmented.svelte"
	import TokenChart from "./TokenChart.svelte"
	import Totals from "./Totals.svelte"
	import UsageList from "./UsageList.svelte"
	import { PageView } from "./view.svelte.ts"
	import ZoneNote from "./ZoneNote.svelte"

	let { me }: { me: string } = $props()

	const view = new PageView()
	const paths = $derived(overviewPaths(view.shown))
	const list = $derived(resource<UsageAnswer>(paths.list))
	const chart = $derived(paths.chart === null ? null : resource<UsageAnswer>(paths.chart))
	const people = $derived(resource<{ people: Person[] }>(paths.people))
	const roles = $derived(people.data ? rolesOf(people.data.people, me) : null)
	const error = $derived(list.error ?? chart?.error ?? people.error)
	const monthly = $derived(view.shown.period === "12m")

	const outside = $derived(list.data ? list.data.outside || list.data.rows.some((row) => row.where !== "node") : false)
	const items = $derived.by((): Item[] => {
		const rows = list.data?.rows ?? []
		const tab = view.shown.tab
		if (tab === "app") {
			return groupBy(rows, (row) => row.app ?? "").map((g) => {
				const whom = new Set(
					rows.filter((row) => row.app === g.key && row.who?.kind === "person").map((row) => row.who?.ref),
				)
				return {
					key: g.key,
					name: g.first.app_title || g.key,
					sub: plural(whom.size, "person", "people"),
					row: g.total,
					href: `/usage/view/?app=${encodeURIComponent(g.key)}`,
				}
			})
		}
		if (tab === "who") {
			const out = whoItems(rows, roles ?? new Map())
			const used = new Set(rows.map((row) => row.who?.id))
			for (const person of (people.data?.people ?? []).filter((p) => !used.has(p.id))) {
				out.push({ key: `none ${person.id}`, name: person.name, sub: roles?.get(person.id), row: null })
			}
			return out
		}
		return modelItems(rows, true)
	})
</script>

{#if error}
	<ErrorNote {error} />
{:else if list.data && roles && people.data && (view.shown.period === "1" || chart?.data)}
	{@const answer = list.data}
	<Controls view={view.chosen} change={view.change} {outside} />
	{#if answer.total.requests === 0}
		{#if view.shown.period === "12m" && view.shown.where === "all"}
			<Empty title="No AI use yet.">It shows here once someone uses an app.</Empty>
		{:else}
			<Empty title="No AI use {PERIOD_WORDS[view.shown.period]}.">Try a longer period.</Empty>
		{/if}
		<ZoneNote zone={answer.zone} change />
	{:else}
		<Totals total={answer.total} cost={outside && view.shown.where !== "node"} />
		{#if chart?.data && view.shown.period !== "1"}
			{@const data = chart.data}
			{#key `${data.from} ${data.to} ${view.shown.split} ${view.shown.where}`}
				<TokenChart
					data={chartOf(data, monthly, splitBy(view.shown.split))}
					{monthly}
					show={view.chosen.show}
					onshow={(show) => view.change({ show })}
					split={view.chosen.split}
					onsplit={(split) => view.change({ split })}
				/>
			{/key}
		{/if}
		<Segmented
			label="Show"
			size="lg"
			fill="always"
			value={view.chosen.tab}
			onchange={(tab) => view.change({ tab, split: tab === "model" ? view.chosen.split : tab })}
			options={[
				["app", "Apps"],
				["who", "People"],
				["model", "Models"],
			]}
		/>
		<UsageList {items} share />
		<ZoneNote zone={answer.zone} change />
	{/if}
{/if}
