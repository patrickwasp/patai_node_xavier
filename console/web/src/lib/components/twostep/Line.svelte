<script lang="ts">
	import type { Snippet } from "svelte"

	let {
		icon,
		title,
		sub,
		action,
	}: { icon?: Snippet; title: string | Snippet; sub?: string; action?: Snippet } = $props()
</script>

<div class="flex min-h-12 items-center gap-3 border-t px-4 py-2.5 first-of-type:border-t-0 [h2+&]:border-t-0">
	{@render icon?.()}
	<span class="grid min-w-0 flex-1">
		<span>{#if typeof title === "string"}{title}{:else}{@render title()}{/if}</span>
		{#if sub}<span class="text-xs text-muted-foreground">{sub}</span>{/if}
	</span>
	{@render action?.()}
</div>
