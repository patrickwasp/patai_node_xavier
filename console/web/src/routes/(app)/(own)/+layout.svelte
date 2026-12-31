<!-- Everyone's own pages: the grid and Account. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import Main from "#lib/components/shell/Main.svelte"

	let { children }: { children: Snippet } = $props()
</script>

<Main class="mx-auto max-w-6xl px-4">
	<div class="grid max-w-3xl content-start gap-4" style="view-transition-name: page">{@render children()}</div>
</Main>
