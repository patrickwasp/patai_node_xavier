<!-- One thing that needs the owner: its state's icon, what it is, what happened, and the page it's fixed on. -->
<script lang="ts">
	import type { Need } from "#lib/needs.ts"
	import { tones } from "#lib/tones.ts"
	import { cn } from "#lib/utils.ts"
	import CircleArrowUp from "@lucide/svelte/icons/circle-arrow-up"
	import ListRow from "./ListRow.svelte"

	let { need }: { need: Need } = $props()
	const Icon = $derived(need.level === "unknown" ? CircleArrowUp : tones[need.level].icon)
</script>

<ListRow href={need.href} name={need.what} sub={need.line}>
	{#snippet icon()}<Icon aria-hidden="true" class={cn("size-5 shrink-0", tones[need.level].text)} />{/snippet}
</ListRow>
