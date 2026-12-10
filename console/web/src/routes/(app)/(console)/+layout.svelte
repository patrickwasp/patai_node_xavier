<!-- A console page: owners only. On a desktop the list of the console's pages is beside it; on a phone, the way back to
     the list (or, from an app or a usage row, to Apps or Usage). The list stays put on a page change: only the page
     beside it changes. -->
<script lang="ts">
	import { page } from "$app/state"
	import type { Snippet } from "svelte"
	import BackLink from "#lib/components/BackLink.svelte"
	import SideList from "#lib/components/shell/SideList.svelte"
	import { buttonVariants } from "#lib/components/ui/button/index.ts"
	import { CONSOLE_HOME } from "#lib/console.ts"
	import { isOwner, session, title } from "#lib/state/node.svelte.ts"
	import { cn } from "#lib/utils.ts"

	let { children }: { children: Snippet } = $props()
	const path = $derived(page.url.pathname.replace(/(.)\/$/, "$1"))
	const owner = $derived(isOwner(session().data))
	const fromApp = $derived(path === "/apps/app")
	// A usage row's own page goes back to Usage, on a desktop too: the list beside it marks only Usage.
	const fromUsage = $derived(path === "/usage/view")
</script>

<svelte:head>{#if !owner}<title>{title()}</title>{/if}</svelte:head>

{#if !owner}
	<div class="grid justify-items-start gap-4 py-6">
		<h1 class="text-xl font-semibold">Only owners can open this page.</h1>
		<a href="/" class={buttonVariants()}>Your apps</a>
	</div>
{:else if path === CONSOLE_HOME.slice(0, -1)}
	{@render children()}
{:else}
	<div class="grid gap-x-10 md:grid-cols-[14rem_minmax(0,1fr)]">
		<SideList />
		<div class="grid max-w-3xl min-w-0 content-start gap-4" style="view-transition-name: page">
			<BackLink
				href={fromUsage ? "/usage/" : fromApp ? "/apps/" : CONSOLE_HOME}
				class={cn("-mb-3", !fromUsage && "md:hidden")}
			>
				{fromUsage ? "Usage" : fromApp ? "Apps" : "Console"}
			</BackLink>
			{@render children()}
		</div>
	</div>
{/if}
