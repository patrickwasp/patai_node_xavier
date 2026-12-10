<!-- The node's own pages (console/web): what a visitor may see, decided from what the node says it is. -->
<script lang="ts">
	import "../app.css"
	import { onNavigate } from "$app/navigation"
	import type { Snippet } from "svelte"
	import Notice from "#lib/components/Notice.svelte"
	import SoloPage from "#lib/components/SoloPage.svelte"
	import { takeClaimCode } from "#lib/browser.ts"
	import { identity, title } from "#lib/state/node.svelte.ts"

	let { children }: { children: Snippet } = $props()
	const node = $derived(identity().data)

	// First of all, before anything can carry the code into another address.
	takeClaimCode()

	// A page change swaps what's under the bar in a short crossfade (app.css); nothing moves, and with reduced motion
	// nothing fades either.
	onNavigate((navigation) => {
		if (!document.startViewTransition || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return
		if (navigation.from?.url.pathname === navigation.to?.url.pathname) return
		return new Promise((resolve) => {
			document.startViewTransition(async () => {
				resolve()
				await navigation.complete
			})
		})
	})
</script>

<svelte:head>
	{#if node?.state === "recovery"}<title>{title("Needs service")}</title>{:else if node?.state === "unclaimable"}<title
		>{title()}</title
	>{/if}
</svelte:head>

{#if node?.state === "recovery"}
	<SoloPage name={node.name} title="This node needs service">
		{#if node.fault}<p class="font-mono text-sm">{node.fault}</p>{/if}
	</SoloPage>
{:else if node?.state === "unclaimable"}
	<SoloPage name={node.name} title="This node has no claim code">
		<Notice level="warn">Run <code class="font-mono">sudo patai-console new-claim</code> on the node, or reflash it.</Notice>
	</SoloPage>
{:else}
	{@render children()}
{/if}
