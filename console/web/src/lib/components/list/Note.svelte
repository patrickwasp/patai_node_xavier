<!-- The quiet line under what it's about, or at a page's foot. -->
<script lang="ts">
	import type { Snippet } from "svelte"

	let { children }: { children: Snippet } = $props()
</script>

<p class="px-1 text-xs text-muted-foreground">{@render children()}</p>
