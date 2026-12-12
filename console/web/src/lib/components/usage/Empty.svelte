<!-- A period with no use. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import { cn } from "#lib/utils.ts"
	import { box } from "#lib/components/list/box.ts"

	let { title, children }: { title: string; children?: Snippet } = $props()
</script>

<div class={cn(box, "px-4 py-7 text-center text-muted-foreground")}>
	<p class="font-medium text-foreground">{title}</p>
	{#if children}<p>{@render children()}</p>{/if}
</div>
