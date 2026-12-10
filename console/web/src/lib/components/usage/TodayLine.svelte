<!-- An app's requests, tokens, images and cost today, in a line. -->
<script lang="ts">
	import type { UsageRow } from "#lib/types.ts"
	import { compact, dollars, plural, tokensOf } from "#lib/usage.ts"

	let { row }: { row: UsageRow | undefined } = $props()
	const bits = $derived.by(() => {
		if (!row || row.requests === 0) return null
		const out = [plural(row.requests, "request", "requests"), `${compact(tokensOf(row))} tokens`]
		if (row.images) out.push(plural(row.images, "image", "images"))
		if (dollars(row)) out.push(dollars(row))
		return out
	})
</script>

{#if bits === null}
	<p class="text-xs text-muted-foreground tabular-nums">Today: nothing yet</p>
{:else}
	<p class="text-xs text-muted-foreground tabular-nums">Today: {bits.join(" · ")}</p>
{/if}
