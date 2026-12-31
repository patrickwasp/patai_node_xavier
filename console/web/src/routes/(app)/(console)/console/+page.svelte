<!-- The console's first page on a phone: its pages, grouped, with search. A desktop has them beside Status instead. -->
<script lang="ts">
	import { goto } from "$app/navigation"
	import { MediaQuery } from "svelte/reactivity"
	import BackLink from "#lib/components/BackLink.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import NeedsBadge from "#lib/components/NeedsBadge.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Find from "#lib/components/shell/Find.svelte"
	import { findPages } from "#lib/console.ts"
	import { iconOf, WIDE } from "#lib/console-nav.ts"
	import { needsCount } from "#lib/state/needs.svelte.ts"
	import { title } from "#lib/state/node.svelte.ts"

	const wide = new MediaQuery(WIDE, false)
	let query = $state("")
	const groups = $derived(findPages(query))
	const needs = $derived(needsCount())
	$effect(() => {
		if (wide.current) void goto("/status/", { replace: true })
	})
</script>

<svelte:head><title>{title("Console")}</title></svelte:head>
{#if !wide.current}
	<div class="grid max-w-3xl content-start gap-4" style="view-transition-name: page">
		<BackLink href="/" class="-mb-3">Home</BackLink>
		<PageTitle>Console</PageTitle>
		<Find bind:query />
		{#if groups.length === 0}
			<p class="px-3 text-sm text-muted-foreground">No match.</p>
		{:else}
			{#each groups as group (group.title)}
				<Section title={group.title}>
					<List>
						{#each group.pages as item (item.href)}
							{@const Icon = iconOf(item.href)}
							<ListRow href={item.href} name={item.label}>
								{#snippet icon()}<Icon aria-hidden="true" class="size-5 shrink-0 text-muted-foreground" />{/snippet}
								{#snippet end()}
									<span>{#if item.href === "/status/" && needs > 0}<NeedsBadge count={needs} />{/if}</span>
								{/snippet}
							</ListRow>
						{/each}
					</List>
				</Section>
			{/each}
		{/if}
	</div>
{/if}
