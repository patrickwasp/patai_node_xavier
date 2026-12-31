<!-- The page itself, under the bar: its space at the sides and ends, and for an owner a network change being tried. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import NetworkTrialBanner from "#lib/components/system/NetworkTrialBanner.svelte"
	import { isOwner, session } from "#lib/state/node.svelte.ts"
	import { cn } from "#lib/utils.ts"

	let { children, class: className = "" }: { children: Snippet; class?: string } = $props()
	const owner = $derived(isOwner(session().data))
</script>

<main class={cn("grid min-w-0 content-start gap-4 pt-4 pb-[calc(3rem+env(safe-area-inset-bottom))] md:pt-6", className)}>
	{#if owner}<NetworkTrialBanner />{/if}
	{@render children()}
</main>
