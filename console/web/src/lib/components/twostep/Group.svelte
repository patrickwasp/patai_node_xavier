<script lang="ts">
	import type { Snippet } from "svelte"

	let { title, children }: { title: string; children: Snippet } = $props()
</script>

<section class="overflow-hidden rounded-xl border bg-card">
	<h2 class="px-4 pt-3.5 pb-1.5 font-mono text-[0.75rem] font-medium tracking-[0.16em] text-muted-foreground uppercase">
		{title}
	</h2>
	{@render children()}
</section>
