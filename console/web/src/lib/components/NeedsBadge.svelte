<script lang="ts">
	import { cn } from "#lib/utils.ts"

	let { count, class: className = "" }: { count: number; class?: string } = $props()
</script>

<span
	class={cn(
		"inline-grid h-5 min-w-5 shrink-0 place-items-center rounded-full bg-warn-text px-1.5 text-xs leading-none font-semibold text-background tabular-nums",
		className,
	)}
>
	{count}<span class="sr-only">{count === 1 ? " thing needs you" : " things need you"}</span>
</span>
