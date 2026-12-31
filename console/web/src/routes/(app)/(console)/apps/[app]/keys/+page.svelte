<!-- The API keys that reach an app's APIs, with their limits. -->
<script lang="ts">
	import { page } from "$app/state"
	import Keys from "#lib/components/apps/Keys.svelte"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const name = $derived(page.params.app ?? "")
	const app = $derived(status.data?.apps.find((item) => item.name === name))
	let creating = $state(false)
</script>

{#if app}
	<SubHead {name} app={app.title} title="Keys">
		{#snippet action()}<Button onclick={() => (creating = true)}>Add a key</Button>{/snippet}
	</SubHead>
	<Keys {app} bind:creating />
{/if}
