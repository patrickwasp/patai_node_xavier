<!-- The node's time zone: its days turn at midnight there, for usage and keys' daily limits. Any owner changes it, with
     no password: it hands nothing out and is undone the same way. -->
<script lang="ts">
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import ZoneChoice from "./ZoneChoice.svelte"

	const r = resource<{ zone: string }>("/api/v1/zone")
	const zone = $derived(r.data?.zone)
	let open = $state(false)
</script>

<Row label="Time zone">
	<span class="inline-flex flex-wrap items-center justify-end gap-x-3 gap-y-1">
		{r.error ?? zone}
		{#if zone}<Button size="sm" variant="outline" onclick={() => (open = true)}>Change</Button>{/if}
	</span>
</Row>
{#if zone}
	<Dialog.Root bind:open>
		<Dialog.Content>
			<ZoneChoice
				{zone}
				onsaved={(saved) => {
					r.set({ zone: saved })
					open = false
				}}
			/>
		</Dialog.Content>
	</Dialog.Root>
{/if}
