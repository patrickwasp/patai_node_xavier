<script lang="ts">
	import CircleAlert from "@lucide/svelte/icons/circle-exclamation-point"
	import type { Snippet } from "svelte"
	import { cn } from "#lib/utils.ts"

	let {
		error = null,
		children,
		class: className = "",
	}: { error?: string | null; children?: Snippet; class?: string } = $props()
</script>

{#if error || children}
	<div role="alert" class={cn("flex gap-2 rounded-lg border border-destructive/50 bg-destructive/10 p-3 text-sm", className)}>
		<CircleAlert aria-hidden="true" class="mt-0.5 size-4 shrink-0 text-destructive" />
		<p class="min-w-0">{#if children}{@render children()}{:else}{error}{/if}</p>
	</div>
{/if}
