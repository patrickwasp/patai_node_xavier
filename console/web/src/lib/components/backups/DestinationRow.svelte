<!-- The row of where backups go, and the form that changes it. -->
<script lang="ts">
	import ListRow from "#lib/components/list/ListRow.svelte"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { type Backups, kindLabel } from "#lib/backups.ts"
	import DestinationForm from "./DestinationForm.svelte"

	let { backups, onchange }: { backups: Backups; onchange: (next: Backups) => void } = $props()
	let editing = $state(false)
	const destination = $derived(backups.destination)
</script>

<ListRow name="Where they go" onclick={() => (editing = true)}>
	{#snippet sub()}
		{#if destination}{kindLabel(destination.kind)} · <span class="break-all">{backups.where}</span>{:else}Not chosen{/if}
	{/snippet}
</ListRow>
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
