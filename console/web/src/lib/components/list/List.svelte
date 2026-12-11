<!-- Rows in one box, divided by hairlines, as Usage's lists are. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import { box } from "#lib/components/list/box.ts"
	import { cn } from "#lib/utils.ts"

	let { children, class: className = "", label }: { children: Snippet; class?: string; label?: string } = $props()
</script>

<div class={cn(box, className)} role={label ? "list" : undefined} aria-label={label}>{@render children()}</div>
