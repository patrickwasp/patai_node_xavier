<!-- One app's, who's or model's use: its totals and days, and the others it's made of. -->
<script lang="ts">
	import { page } from "$app/state"
	import PageHead from "#lib/components/PageHead.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { Person, UsageAnswer } from "#lib/types.ts"
	import {
		appItems,
		chartOf,
		groupBy,
		kindOf,
		modelItems,
		modelName,
		PARTS,
		PERIOD_WORDS,
		placeOf,
		readSubject,
		rolesOf,
		splitBy,
		whoItems,
		whoOf,
	} from "#lib/usage.ts"
	import Controls from "./Controls.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import { detailPaths } from "./paths.ts"
	import Note from "#lib/components/list/Note.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import TokenChart from "./TokenChart.svelte"
	import Totals from "./Totals.svelte"
	import UsageList from "./UsageList.svelte"
	import { PageView } from "./view.svelte.ts"

	let { me }: { me: string } = $props()

	const view = new PageView()
	const subject = $derived(readSubject(page.url.searchParams))
	const kind = $derived(kindOf(subject))
	const paths = $derived(detailPaths(subject, view.shown))
	const named = $derived(resource<UsageAnswer>(paths.named))
	const list = $derived(resource<UsageAnswer>(paths.list))
	const chart = $derived(paths.chart === null ? null : resource<UsageAnswer>(paths.chart))
	const people = $derived(resource<{ people: Person[] }>(paths.people))
	const roles = $derived(people.data ? rolesOf(people.data.people, me) : null)
	const error = $derived(named.error ?? list.error ?? chart?.error ?? people.error)
	const monthly = $derived(view.shown.period === "12m")

	// Who or what it is, from the last 13 months, whatever the period.
	const heading = $derived.by(() => {
		const first = named.data?.rows[0]
		let title = subject.app ?? subject.who ?? subject.model ?? ""
		let lede = ""
		if (first && kind === "app") title = first.app_title || title
		if (first && kind === "who" && first.who) ({ name: title, sub: lede } = whoOf(first.who, roles ?? new Map()))
		if (first && kind === "model") {
			title = modelName(first)
			lede =
				first.where === "node"
					? "On the node"
					: first.price_in !== undefined && first.price_out !== undefined
						? `${placeOf(first)} · US$${first.price_in} in, US$${first.price_out} out a million tokens`
						: `${placeOf(first)} · No price`
		}
		const outside =
			kind === "model" ? first?.where !== undefined && first.where !== "node" : (list.data?.outside ?? false)
		return { title, lede, outside }
	})
	const rows = $derived(list.data?.rows ?? [])
	const parts = $derived(groupBy(rows, (row) => row.part ?? ""))
</script>

{#snippet apps()}
	<Section title="Apps"><UsageList items={appItems(rows, !subject.app)} /></Section>
{/snippet}
{#snippet who()}
	<Section title="Who"><UsageList items={whoItems(rows, roles ?? new Map())} /></Section>
{/snippet}
{#snippet models()}
	<Section title="Models"><UsageList items={modelItems(rows, true)} /></Section>
{/snippet}

{#if error}
	<PageHead title="Usage" />
	<ErrorNote {error} />
{:else if named.data && list.data && roles && (view.shown.period === "1" || chart?.data)}
	<PageHead title={heading.title} tab="Usage" lede={heading.lede} />
	<Controls view={view.chosen} change={view.change} outside={kind !== "model" && heading.outside} />
	{#if list.data.total.requests === 0}
		<Empty title="No AI use {PERIOD_WORDS[view.shown.period]}">Try a longer period.</Empty>
	{:else}
		<Totals total={list.data.total} cost={heading.outside && view.shown.where !== "node"} />
		{#if chart?.data && view.shown.period !== "1"}
			{@const data = chart.data}
			{#key `${data.from} ${data.to} ${view.shown.where}`}
				<TokenChart
					data={chartOf(data, monthly, splitBy(kind === "app" ? "who" : "app"))}
					{monthly}
					show={view.chosen.show}
					onshow={(show) => view.change({ show })}
				/>
			{/key}
		{/if}
		{#if kind === "app" && !subject.who && parts.some((g) => g.key !== "")}
			<Section title="Parts">
				<UsageList
					items={parts.map((g) => ({ key: g.key, name: PARTS[g.key]?.[0] ?? g.key, sub: PARTS[g.key]?.[1], row: g.total }))}
				/>
			</Section>
		{/if}
		{#if kind === "app" && !subject.who}{@render who()}{/if}
		{#if kind === "app"}{@render models()}{/if}
		{#if kind === "who" && !subject.app}{@render apps()}{/if}
		{#if kind === "who"}{@render models()}{/if}
		{#if kind === "model"}{@render apps()}{/if}
		{#if kind === "model"}{@render who()}{/if}
		{#if kind === "app" && !subject.who}
			<Note>
				<a
					href="/apps/{encodeURIComponent(subject.app ?? '')}/requests/"
					class="underline underline-offset-4 hover:text-foreground">Requests</a
				>, a line each, are on {heading.title}'s page.
			</Note>
		{/if}
	{/if}
{/if}
