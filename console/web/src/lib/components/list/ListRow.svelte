<!-- One row of a list, as on Usage: a name and a quiet line under it, then a figure, and a chevron when it opens a page
     of its own. The whole row is the link. Instead of a figure it can hold one control at its end, such as a switch or
     Copy, and then it isn't a link. -->
<script lang="ts">
	import ChevronRight from "@lucide/svelte/icons/chevron-right"
	import type { Snippet } from "svelte"
	import { cn } from "#lib/utils.ts"

	let {
		href,
		name,
		sub,
		value,
		icon,
		end,
		mono = false,
		class: className = "",
	}: {
		href?: string
		name: string | Snippet
		sub?: string | Snippet | null
		value?: string | null
		icon?: Snippet
		/** A control at the row's end, in place of a figure and chevron. */
		end?: Snippet
		mono?: boolean
		class?: string
	} = $props()

	const look = $derived(
		cn(
			"grid min-h-14 items-center gap-3 border-t px-4 py-2 first:border-t-0",
			icon ? "grid-cols-[auto_minmax(0,1fr)_auto]" : "grid-cols-[minmax(0,1fr)_auto]",
			href && (icon ? "grid-cols-[auto_minmax(0,1fr)_auto_1rem]" : "grid-cols-[minmax(0,1fr)_auto_1rem]"),
			href && "outline-none hover:bg-muted focus-visible:bg-muted",
			className,
		),
	)
</script>

{#snippet inner()}
	{#if icon}{@render icon()}{/if}
	<span class="grid min-w-0">
		<span class={cn(mono ? "font-mono text-sm break-all" : "truncate")}>{#if typeof name === "string"}{name}{:else}{@render name()}{/if}</span>
		{#if sub}
			<span class="text-xs text-muted-foreground">{#if typeof sub === "string"}{sub}{:else}{@render sub()}{/if}</span>
		{/if}
	</span>
	{#if end}
		{@render end()}
	{:else}
		<span class="text-right text-sm whitespace-nowrap text-muted-foreground tabular-nums">{value ?? ""}</span>
	{/if}
	{#if href}<ChevronRight aria-hidden="true" class="size-4 text-[var(--rule)]" />{/if}
{/snippet}

{#if href}
	<a {href} class={look}>{@render inner()}</a>
{:else}
	<div class={look}>{@render inner()}</div>
{/if}
