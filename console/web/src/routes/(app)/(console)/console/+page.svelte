<!-- The console's first page on a phone: its pages, grouped, with search. A desktop has them beside Status instead. -->
<script lang="ts">
	import { goto } from "$app/navigation"
	import ChevronRight from "@lucide/svelte/icons/chevron-right"
	import { MediaQuery } from "svelte/reactivity"
	import BackLink from "#lib/components/BackLink.svelte"
	import NeedsBadge from "#lib/components/NeedsBadge.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Find from "#lib/components/shell/Find.svelte"
	import { findPages } from "#lib/console.ts"
	import { ICONS, WIDE } from "#lib/console-nav.ts"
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
		<BackLink href="/" class="-mb-3">Apps</BackLink>
		<PageTitle>Console</PageTitle>
		<Find bind:query />
		{#if groups.length === 0}
			<p class="px-3 text-sm text-muted-foreground">No match.</p>
		{:else}
			{#each groups as group (group[0].href)}
				<ul class="overflow-hidden rounded-xl border bg-card">
					{#each group as item (item.href)}
						{@const Icon = ICONS[item.href]}
						<li class="border-t first:border-t-0">
							<a href={item.href} class="flex min-h-12 items-center gap-3 px-4 hover:bg-muted">
								<Icon aria-hidden="true" class="size-5 shrink-0 text-muted-foreground" />
								{item.label}
								<span class="ml-auto flex items-center gap-2">
									{#if item.href === "/status/" && needs > 0}<NeedsBadge count={needs} />{/if}
									<ChevronRight aria-hidden="true" class="size-4 shrink-0 text-muted-foreground/60" />
								</span>
							</a>
						</li>
					{/each}
				</ul>
			{/each}
		{/if}
	</div>
{/if}
