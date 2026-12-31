<!-- Nothing to show, in place of what would be: a period with no use, a list with nothing in it yet. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import { cn } from "#lib/utils.ts"
	import { box } from "./box.ts"

	let { title, children, action }: { title: string; children?: Snippet; action?: Snippet } = $props()
</script>

<div class={cn(box, "grid justify-items-center px-4 py-7 text-center text-muted-foreground")}>
	<p class="font-medium text-foreground">{title}</p>
	{#if children}<p>{@render children()}</p>{/if}
	{#if action}<div class="mt-3">{@render action()}</div>{/if}
</div>
