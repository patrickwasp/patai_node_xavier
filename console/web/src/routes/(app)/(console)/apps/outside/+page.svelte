<!-- Models from services: chat models of outside services an owner adds with a key, for the apps they choose. -->
<script lang="ts">
	import OutsideModels from "#lib/components/apps/outside/OutsideModels.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
</script>

<PageHead title="Models from services" />
{#if status.data}<OutsideModels apps={status.data.apps} />{/if}
