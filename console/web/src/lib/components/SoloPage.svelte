<!-- The page shape for everything before a sign-in: the node's name over one card. -->
<script lang="ts">
	import type { Snippet } from "svelte"

	let { name, title, children }: { name?: string; title: string; children: Snippet } = $props()
</script>

<main class="mx-auto grid min-h-svh w-full max-w-md content-center gap-4 px-4 py-8">
	<div class="grid gap-1">
		{#if name}<p class="font-mono text-sm text-muted-foreground">{name}</p>{/if}
		<h1 class="text-2xl font-semibold">{title}</h1>
	</div>
	{@render children()}
</main>
