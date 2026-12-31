<!-- A native list of choices, the size of the text boxes beside it. -->
<script lang="ts">
	import type { HTMLSelectAttributes } from "svelte/elements"
	import { cn } from "#lib/utils.ts"

	let { value = $bindable(), class: className, children, ...rest }: HTMLSelectAttributes = $props()
</script>

<select
	bind:value
	class={cn(
		"h-11 w-full min-w-0 rounded-lg border border-input bg-transparent px-2 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 md:text-sm dark:bg-input/30",
		className,
	)}
	{...rest}
>
	{@render children?.()}
</select>
