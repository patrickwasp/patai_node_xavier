<!-- A titled part of a page, its label in mono capitals above what it holds, as on Usage: APPS, WHO, MODELS. -->
<script lang="ts">
	import type { Snippet } from "svelte"

	let { title, children }: { title: string; children: Snippet } = $props()
</script>

<section class="grid gap-2">
	<h2 class="px-1 font-mono text-[0.75rem] font-medium tracking-[0.16em] text-muted-foreground uppercase">{title}</h2>
	{@render children()}
</section>
