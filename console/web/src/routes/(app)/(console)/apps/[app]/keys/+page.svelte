<!-- The API keys that reach an app's APIs, with their limits. -->
<script lang="ts">
	import { page } from "$app/state"
	import Keys from "#lib/components/apps/Keys.svelte"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import { box } from "#lib/components/list/box.ts"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const name = $derived(page.params.app ?? "")
	const app = $derived(status.data?.apps.find((item) => item.name === name))
</script>

{#if app}
	<SubHead {name} app={app.title} title="Keys" />
	<div class={cn(box, "grid gap-3 p-4")}><Keys {app} /></div>
{/if}
