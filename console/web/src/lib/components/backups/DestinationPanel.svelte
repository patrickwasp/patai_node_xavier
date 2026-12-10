<!-- Where backups go, and the form that changes it. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { type Backups, kindLabel } from "#lib/backups.ts"
	import DestinationForm from "./DestinationForm.svelte"

	let { backups, onchange }: { backups: Backups; onchange: (next: Backups) => void } = $props()
	let editing = $state(false)
	const destination = $derived(backups.destination)
</script>

<Panel id="destination" title="Where backups go">
	{#if destination}
		<dl class="grid gap-1.5">
			<Row label="Kind">{kindLabel(destination.kind)}</Row>
			<Row label="Where"><span class="font-mono text-xs break-all">{backups.where}</span></Row>
		</dl>
	{:else}
		<Muted>Nowhere yet.</Muted>
	{/if}
	<Button variant="outline" onclick={() => (editing = true)}>{destination ? "Change" : "Choose"}</Button>
	<Dialog.Root bind:open={editing}>
		<Dialog.Content class="max-h-[90vh] overflow-y-auto">
			{#if editing}
				<DestinationForm
					{backups}
					onsaved={(next) => {
						onchange(next)
						editing = false
					}}
					oncancel={() => (editing = false)}
				/>
			{/if}
		</Dialog.Content>
	</Dialog.Root>
</Panel>
