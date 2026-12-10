<!-- A sentence that needs to stand out, in the colour of its level. Busy, it's something under way, which keeps its
     place and size when its result takes over. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import type { Level } from "#lib/health.ts"
	import { tones } from "#lib/tones.ts"
	import { cn } from "#lib/utils.ts"
	import Spinner from "./Spinner.svelte"

	let {
		level,
		title,
		children,
		class: className = "",
		busy = false,
	}: { level: Level; title?: string | Snippet; children?: Snippet; class?: string; busy?: boolean } = $props()
	const tone = $derived(tones[level])
</script>

<div role={busy ? "status" : undefined} class={cn("flex gap-3 rounded-lg border p-3 text-sm", tone.box, className)}>
	{#if busy}
		<Spinner class={cn("mt-0.5 size-4 shrink-0", tone.text)} />
	{:else}
		<tone.icon aria-hidden="true" class={cn("mt-0.5 size-4 shrink-0", tone.text)} />
	{/if}
	<div class="grid min-w-0 gap-1">
		{#if title}
			<p class="font-medium">{#if typeof title === "string"}{title}{:else}{@render title()}{/if}</p>
		{/if}
		{#if children}<div class="text-foreground/90">{@render children()}</div>{/if}
	</div>
</div>
