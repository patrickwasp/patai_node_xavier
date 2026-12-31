<!-- One fact in a List: what it is on the left, its value on the right, whole however long. A control, such as Change or
     Copy, can follow it. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import { cn } from "#lib/utils.ts"

	let {
		label,
		value,
		mono = false,
		end,
		children,
	}: { label: string; value?: string | null; mono?: boolean; end?: Snippet; children?: Snippet } = $props()
</script>

<div class="flex min-h-12 items-center gap-4 border-t px-4 py-2 first:border-t-0">
	<span class="shrink-0">{label}</span>
	<span
		class={cn("ml-auto min-w-0 text-right text-muted-foreground tabular-nums", mono && "font-mono text-xs break-all select-all")}
		>{#if children}{@render children()}{:else}{value ?? "Not known"}{/if}</span
	>
	{@render end?.()}
</div>
