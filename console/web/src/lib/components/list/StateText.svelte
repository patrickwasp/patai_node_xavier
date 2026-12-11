<!-- A state in words. Only one that needs someone has a colour, and then always its icon too (patai_docs
     design/README.md, Colour). -->
<script lang="ts">
	import type { Level } from "#lib/health.ts"
	import { tones } from "#lib/tones.ts"
	import { cn } from "#lib/utils.ts"

	let { level, text, class: className = "" }: { level: Level; text: string; class?: string } = $props()
	const tone = $derived(tones[level])
	const marked = $derived(level === "warn" || level === "bad")
</script>

{#if marked}
	<span class={cn("inline-flex items-center gap-1", tone.text, className)}>
		<tone.icon aria-hidden="true" class="size-3.5 shrink-0" />{text}
	</span>
{:else}
	<span class={className}>{text}</span>
{/if}
