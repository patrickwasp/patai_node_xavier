<!-- Choices in a row, the chosen one in ink. -->
<script lang="ts" generics="T extends string">
	import { cn } from "#lib/utils.ts"

	let {
		label,
		options,
		value,
		onchange,
		size = "md",
		fill,
	}: {
		label: string
		options: [T, string][]
		value: T
		onchange: (value: T) => void
		size?: "sm" | "md" | "lg"
		/** Across the whole width: always, or on a phone. */
		fill?: "always" | "phone"
	} = $props()
</script>

<div
	role="group"
	aria-label={label}
	class={cn(
		"inline-flex gap-0.5 rounded-full border bg-card p-[3px]",
		fill === "always" && "flex w-full",
		fill === "phone" && "flex w-full md:inline-flex md:w-auto",
	)}
>
	{#each options as [option, text] (option)}
		<button
			type="button"
			aria-pressed={option === value}
			onclick={() => onchange(option)}
			class={cn(
				"rounded-full font-medium whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
				size === "sm" && "min-h-[30px] px-2.5 text-[0.75rem]",
				size === "md" && "min-h-[34px] px-3 text-xs",
				size === "lg" && "min-h-[38px] px-3 text-sm",
				fill === "always" && "flex-1",
				fill === "phone" && "flex-1 px-1.5 md:flex-none md:px-3",
				option === value && "bg-primary text-primary-foreground hover:text-primary-foreground",
			)}
		>
			{text}
		</button>
	{/each}
</div>
