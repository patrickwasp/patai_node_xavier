<!-- On or off, at once: no Save (NN/g, Apple's HIG: a switch only in a list row). The button is 44 px square at least, the
     track inside it smaller. -->
<script lang="ts">
	import { cn } from "#lib/utils.ts"

	let {
		checked,
		label,
		disabled = false,
		onchange,
	}: { checked: boolean; label: string; disabled?: boolean; onchange: (next: boolean) => void } = $props()
</script>

<button
	type="button"
	role="switch"
	aria-checked={checked}
	aria-label={label}
	{disabled}
	onclick={() => onchange(!checked)}
	class="group -mr-1.5 grid h-11 w-14 shrink-0 place-items-center rounded-full outline-none disabled:opacity-40"
>
	<span
		class={cn(
			"relative h-[26px] w-11 rounded-full group-focus-visible:ring-2 group-focus-visible:ring-ring",
			checked ? "bg-primary" : "bg-[var(--rule)]",
		)}
	>
		<span class={cn("absolute top-[3px] size-5 rounded-full bg-background shadow-sm", checked ? "left-[21px]" : "left-[3px]")}
		></span>
	</span>
</button>
