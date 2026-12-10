<!-- Everyone's own pages: the grid and Account. -->
<script lang="ts">
	import type { Snippet } from "svelte"

	let { children }: { children: Snippet } = $props()
</script>

<div class="grid max-w-3xl content-start gap-4" style="view-transition-name: page">{@render children()}</div>
