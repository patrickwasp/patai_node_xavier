<!-- Choices in a row, the chosen one in ink. Each is a button, or, with href, a link to the view it chooses. -->
<script lang="ts" generics="T extends string">
	import { cn } from "#lib/utils.ts"

	let {
		label,
		options,
		value,
		onchange,
		href,
		size = "md",
		fill,
	}: {
		label: string
		options: [T, string][]
		value: T
		onchange?: (value: T) => void
		href?: (value: T) => string
		size?: "sm" | "md" | "lg"
		/** Across the whole width: always, or on a phone. */
		fill?: "always" | "phone"
	} = $props()
</script>

{#snippet choice([option, text]: [T, string])}
	{@const on = option === value}
	{@const look = cn(
		// The box is smaller than a finger: what takes the tap reaches past it.
		"relative inline-flex items-center justify-center rounded-full font-medium whitespace-nowrap text-muted-foreground outline-none after:absolute after:inset-x-0 after:-inset-y-[7px] hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
		size === "sm" && "min-h-[30px] px-2.5 text-[0.75rem]",
		size === "md" && "min-h-[34px] px-3 text-xs",
		size === "lg" && "min-h-[38px] px-3 text-sm",
		fill === "always" && "flex-1",
		fill === "phone" && "flex-1 px-1.5 md:flex-none md:px-3",
		on && "bg-primary text-primary-foreground hover:text-primary-foreground",
	)}
	{#if href}
		<a href={href(option)} aria-current={on ? "page" : undefined} class={look}>{text}</a>
	{:else}
		<button type="button" aria-pressed={on} onclick={() => onchange?.(option)} class={look}>{text}</button>
	{/if}
{/snippet}

<div
	role="group"
	aria-label={label}
	class={cn(
		"inline-flex gap-0.5 rounded-full border bg-card p-[3px]",
		fill === "always" && "flex w-full",
		fill === "phone" && "flex w-full md:inline-flex md:w-auto",
	)}
>
	{#each options as option (option[0])}{@render choice(option)}{/each}
</div>
