<!-- When a day turns, in the node's time zone, and for an owner where to change it. -->
<script lang="ts">
	import Note from "#lib/components/list/Note.svelte"
	import { zoneLabel } from "#lib/format.ts"

	let { zone, change = false }: { zone: string; change?: boolean } = $props()
</script>

<Note>
	Days turn at midnight, {zoneLabel(zone)}.{#if change}{" "}<a href="/system/clock/" class="underline underline-offset-4 hover:text-foreground"
			>Change</a
		>{/if}
</Note>
