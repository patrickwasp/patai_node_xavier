<!-- An app's requests, a line each. Its use by day, person and model is on Usage. -->
<script lang="ts">
	import { page } from "$app/state"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import RequestLog from "#lib/components/usage/RequestLog.svelte"
	import { STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const name = $derived(page.params.app ?? "")
	const app = $derived(status.data?.apps.find((item) => item.name === name))
	let log = $state<RequestLog>()
</script>

{#if app}
	<SubHead {name} app={app.title} title="Requests">
		{#snippet action()}<Button variant="outline" onclick={() => void log?.refresh()}>Refresh</Button>{/snippet}
	</SubHead>
	<RequestLog {app} bind:this={log} />
	<Note>
		By day, person and model: <a href="/usage/view/?app={encodeURIComponent(name)}" class="underline underline-offset-4">Usage</a>.
	</Note>
{/if}
