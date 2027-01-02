<!-- The list down the side of every console page, on a desktop. It fills the height under the bar and scrolls by itself,
     so the page beside it never moves it. Its highlight moves at once on a click: it's outside the page, so it never
     waits for one. -->
<script lang="ts">
	import { page } from "$app/state"
	import { onMount } from "svelte"
	import BackLink from "#lib/components/BackLink.svelte"
	import NeedsBadge from "#lib/components/NeedsBadge.svelte"
	import { consolePageOf, findPages } from "#lib/console.ts"
	import { iconOf } from "#lib/console-nav.ts"
	import { has } from "#lib/state/node.svelte.ts"
	import { needsCount } from "#lib/state/needs.svelte.ts"
	import { sectionLabel } from "#lib/components/list/box.ts"
	import { cn } from "#lib/utils.ts"
	import Find from "./Find.svelte"

	let query = $state("")
	const path = $derived(page.url.pathname.replace(/(.)\/$/, "$1"))
	const here = $derived(consolePageOf(path))
	const groups = $derived(findPages(query, has))
	const needs = $derived(needsCount())

	// In a window too short for the whole list, a page opened by its address may be below what shows.
	let list: HTMLElement
	onMount(() => {
		const current = list.querySelector<HTMLElement>("[aria-current]")
		if (!current) return
		const under = current.getBoundingClientRect().bottom - list.getBoundingClientRect().bottom
		if (under > 0) list.scrollTop = under + 24
	})
</script>

<nav
	bind:this={list}
	aria-label="Console"
	class="sticky top-(--bar) -mx-2 hidden h-[calc(100dvh-var(--bar))] content-start gap-4 self-start overflow-y-auto overscroll-contain px-2 py-6 [scrollbar-width:thin] md:grid"
>
	<BackLink href="/">Home</BackLink>
	<Find bind:query />
	{#if groups.length === 0}
		<p class="px-3 text-sm text-muted-foreground">No match.</p>
	{:else}
		{#each groups as group (group.title)}
			<div class="grid gap-1">
				<h2 id="group-{group.title}" class={cn(sectionLabel, "px-3")}>{group.title}</h2>
				<ul aria-labelledby="group-{group.title}" class="grid gap-0.5">
				{#each group.pages as item (item.href)}
					{@const Icon = iconOf(item.href)}
					{@const current = here?.href === item.href}
					<li>
						<a
							href={item.href}
							aria-current={current ? (path === item.href.slice(0, -1) ? "page" : "true") : undefined}
							class={cn(
								"flex min-h-10 items-center gap-3 rounded-md px-3 text-sm text-muted-foreground hover:bg-muted hover:text-foreground",
								current && "bg-muted font-medium text-foreground",
							)}
						>
							<Icon aria-hidden="true" class="size-4 shrink-0" />
							{item.label}
							{#if item.href === "/status/" && needs > 0}<NeedsBadge count={needs} class="ml-auto" />{/if}
						</a>
					</li>
				{/each}
				</ul>
			</div>
		{/each}
	{/if}
</nav>
