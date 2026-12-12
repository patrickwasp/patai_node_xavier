<!-- Models from services: chat models of outside services an owner adds with a key, for the apps they choose. -->
<script lang="ts">
	import BackLink from "#lib/components/BackLink.svelte"
	import OutsideModels from "#lib/components/apps/outside/OutsideModels.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
</script>

<svelte:head><title>{tabTitle("Models from services")}</title></svelte:head>
<BackLink href="/apps/" class="-mb-3">Apps</BackLink>
<PageTitle>Models from services</PageTitle>
{#if status.data}<OutsideModels apps={status.data.apps} />{/if}
