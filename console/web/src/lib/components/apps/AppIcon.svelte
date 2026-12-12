<!-- An app's icon, as the grid has it, or its first letter for one with none, such as the AI API. -->
<script lang="ts">
	import { cn } from "#lib/utils.ts"

	let { src, title, size = "sm" }: { src?: string | null; title: string; size?: "sm" | "lg" } = $props()
</script>

<span
	class={cn(
		"grid shrink-0 place-items-center overflow-hidden border bg-card font-semibold text-muted-foreground",
		size === "sm" ? "size-8 rounded-lg text-sm" : "size-14 rounded-[14px] text-xl",
	)}
	aria-hidden="true"
>
	{#if src}
		<img {src} alt="" width={size === "sm" ? 32 : 56} height={size === "sm" ? 32 : 56} class="size-full" />
	{:else}
		{title.charAt(0)}
	{/if}
</span>
