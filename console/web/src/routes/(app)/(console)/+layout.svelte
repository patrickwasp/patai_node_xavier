<!-- A console page: owners only. On a desktop the list of the console's pages is beside it, and stays put on a page
     change: only the page beside it changes. Each page's own head has its way back (PageHead). -->
<script lang="ts">
	import { page } from "$app/state"
	import type { Snippet } from "svelte"
	import Main from "#lib/components/shell/Main.svelte"
	import SideList from "#lib/components/shell/SideList.svelte"
	import { buttonVariants } from "#lib/components/ui/button/index.ts"
	import { CONSOLE_HOME } from "#lib/console.ts"
	import { isOwner, session, title } from "#lib/state/node.svelte.ts"

	let { children }: { children: Snippet } = $props()
	const path = $derived(page.url.pathname.replace(/(.)\/$/, "$1"))
	const owner = $derived(isOwner(session().data))
</script>

<svelte:head>{#if !owner}<title>{title()}</title>{/if}</svelte:head>

{#if !owner}
	<Main class="mx-auto max-w-6xl px-4">
		<div class="grid justify-items-start gap-4 py-6">
			<h1 class="text-xl font-semibold">Only owners can open this page.</h1>
			<a href="/" class={buttonVariants()}>Your apps</a>
		</div>
	</Main>
{:else if path === CONSOLE_HOME.slice(0, -1)}
	<Main class="mx-auto max-w-6xl px-4">{@render children()}</Main>
{:else}
	<div class="mx-auto grid max-w-6xl gap-x-8 px-4 md:grid-cols-[15rem_minmax(0,1fr)]">
		<SideList />
		<Main class="max-w-3xl">
			<div class="grid min-w-0 content-start gap-4" style="view-transition-name: page">
				{@render children()}
			</div>
		</Main>
	</div>
{/if}
