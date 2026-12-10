<script lang="ts">
	import type { Snippet } from "svelte"

	let { children, hint }: { children: Snippet; hint?: string | Snippet } = $props()
</script>

<div class="grid gap-1">
	<h1 class="text-xl font-semibold">{@render children()}</h1>
	{#if hint}<p class="text-sm text-muted-foreground">{#if typeof hint === "string"}{hint}{:else}{@render hint()}{/if}</p>{/if}
</div>
