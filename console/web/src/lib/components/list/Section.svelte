<!-- A titled part of a page, its label in mono capitals above what it holds, as on Usage: APPS, WHO, MODELS. An action
     that adds to it sits at the label's right; a quiet line about it goes under it. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import Note from "#lib/components/list/Note.svelte"
	import { cn } from "#lib/utils.ts"
	import { sectionLabel } from "./box.ts"

	let {
		title,
		action,
		note,
		id,
		children,
	}: { title: string; action?: Snippet; note?: string | Snippet; id?: string; children: Snippet } = $props()
</script>

<section {id} class="grid min-w-0 gap-2">
	{#if action}
		<div class="flex min-h-9 items-end justify-between gap-3">
			<h2 class={cn(sectionLabel, "px-1")}>{title}</h2>
			{@render action()}
		</div>
	{:else}
		<h2 class={cn(sectionLabel, "px-1")}>{title}</h2>
	{/if}
	{@render children()}
	{#if note}
		<Note>{#if typeof note === "string"}{note}{:else}{@render note()}{/if}</Note>
	{/if}
</section>
