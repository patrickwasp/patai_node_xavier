<!-- A share of something, as a bar, with what it is in words. -->
<script lang="ts">
	import { cn } from "#lib/utils.ts"

	let {
		label,
		share,
		text,
		warn = 1,
		full = 1,
	}: { label: string; share: number; text: string; warn?: number; full?: number } = $props()
	const percent = $derived(Math.round(Math.min(Math.max(share, 0), 1) * 100))
	const colour = $derived(share >= full ? "bg-destructive" : share >= warn ? "bg-warn" : "bg-foreground/60")
</script>

<div class="grid gap-1">
	<div class="flex items-baseline justify-between gap-3">
		<span>{label}</span>
		<span class="text-xs text-muted-foreground tabular-nums">{text}</span>
	</div>
	<div
		role="meter"
		aria-label={label}
		aria-valuemin={0}
		aria-valuemax={100}
		aria-valuenow={percent}
		class="h-2 overflow-hidden rounded-full bg-muted"
	>
		<div class={cn("h-full rounded-full", colour)} style="width: {Math.max(percent, 1)}%"></div>
	</div>
</div>
