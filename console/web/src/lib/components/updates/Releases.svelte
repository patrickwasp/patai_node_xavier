<!-- The release running, and the one before it in the other slot. -->
<script lang="ts">
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import type { Updates } from "#lib/types.ts"

	let { updates, release }: { updates: Updates; release: string } = $props()
	const other = $derived(updates.slots.find((slot) => !slot.booted))
	const waiting = $derived(other?.primary)
	const previous = $derived(
		other?.state === "bad" ? "None" : other ? other.version || "The one it was set up with" : "Not known",
	)
</script>

<Panel title="Releases">
	<dl class="grid gap-1.5">
		<Row label="Running">{release}</Row>
		{#if !updates.installing && !waiting}<Row label="Previous">{previous}</Row>{/if}
	</dl>
</Panel>
