<!-- Models from services: chat models of outside services an owner adds with a key, for the apps they choose. -->
<script lang="ts">
	import OutsideModels from "#lib/components/apps/outside/OutsideModels.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
	let adding = $state(false)
</script>

<PageHead title="Models from services">
	{#snippet action()}<Button onclick={() => (adding = true)}>Add a service</Button>{/snippet}
</PageHead>
{#if status.data}<OutsideModels apps={status.data.apps} bind:adding />{/if}
