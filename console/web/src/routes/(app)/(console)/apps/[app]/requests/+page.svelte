<!-- An app's requests, a line each. Its use by day, person and model is on Usage. -->
<script lang="ts">
	import { page } from "$app/state"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import { box } from "#lib/components/list/box.ts"
	import RequestLog from "#lib/components/usage/RequestLog.svelte"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const name = $derived(page.params.app ?? "")
	const app = $derived(status.data?.apps.find((item) => item.name === name))
</script>

{#if app}
	<SubHead {name} app={app.title} title="Requests" />
	<div class={cn(box, "grid gap-3 p-4")}><RequestLog {app} /></div>
	<p class="px-1 text-sm text-muted-foreground">
		By day, person and model: <a href="/usage/view/?app={encodeURIComponent(name)}" class="underline underline-offset-4">Usage</a>.
	</p>
{/if}
