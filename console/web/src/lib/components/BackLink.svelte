<script lang="ts">
	import ChevronLeft from "@lucide/svelte/icons/chevron-left"
	import type { Snippet } from "svelte"
	import { cn } from "#lib/utils.ts"

	let { href, children, class: className = "" }: { href: string; children: Snippet; class?: string } = $props()
</script>

<a
	{href}
	class={cn(
		"-ml-2 inline-flex min-h-11 items-center gap-0.5 self-start justify-self-start rounded-md pr-2 text-sm font-medium text-muted-foreground hover:text-foreground",
		className,
	)}
>
	<ChevronLeft aria-hidden="true" class="size-5" />
	{@render children()}
</a>
