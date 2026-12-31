<!-- The head of a page: its tab's title, the way back, its name, and at most one action. The way back is the page above it
     in the console's tree (lib/console.ts); from a page of the side list it's the list itself, which only a phone needs.
     `back` says otherwise, for a page under something the tree doesn't name, such as an app. -->
<script lang="ts">
	import { page } from "$app/state"
	import { untrack, type Snippet } from "svelte"
	import BackLink from "#lib/components/BackLink.svelte"
	import { CONSOLE_HOME, inConsole, parentOf } from "#lib/console.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"

	let {
		title,
		tab,
		lede,
		back,
		action,
	}: {
		title: string
		/** The tab's title, where the page's name alone wouldn't say which it is. */
		tab?: string
		/** A quiet line under the name. */
		lede?: string
		back?: { href: string; label: string }
		action?: Snippet
	} = $props()
	// Its own page's: the address changes a moment before the page does.
	const path = untrack(() => page.url.pathname)
	const above = $derived(back ?? parentOf(path))
</script>

<svelte:head><title>{tabTitle(tab ?? title)}</title></svelte:head>
<div class="grid">
	{#if above}
		<BackLink href={above.href}>{above.label}</BackLink>
	{:else if inConsole(path)}
		<BackLink href={CONSOLE_HOME} class="md:hidden">Console</BackLink>
	{/if}
	<div class="flex min-h-9 items-center justify-between gap-3">
		<h1 class="min-w-0 text-xl font-semibold">{title}</h1>
		{@render action?.()}
	</div>
	{#if lede}<p class="text-sm text-muted-foreground">{lede}</p>{/if}
</div>
