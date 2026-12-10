<!-- One fact: a label on the left, its value on the right. -->
<script lang="ts">
	import type { Snippet } from "svelte"

	let { label, children }: { label: string; children: Snippet } = $props()
</script>

<div class="flex items-baseline justify-between gap-4">
	<dt class="shrink-0 text-muted-foreground">{label}</dt>
	<dd class="min-w-0 text-right">{@render children()}</dd>
</div>
