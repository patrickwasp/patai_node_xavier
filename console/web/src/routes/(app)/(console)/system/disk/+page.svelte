<!-- Data disk: how full it is, or, when it can't be used, why and what to do. -->
<script lang="ts">
	import DiskQuestion from "#lib/components/DiskQuestion.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { box } from "#lib/components/list/box.ts"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { bytes } from "#lib/format.ts"
	import { diskTitle, needsAnswer } from "#lib/disk.ts"
	import { dataDisk } from "#lib/report.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { DiskStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const r = resource<DiskStatus>("/api/v1/disk")
	const disk = $derived(r.data)
	const status = resource<unknown>("/api/v1/status")
	const filled = $derived(dataDisk(status.data))
</script>

<PageHead title="Data disk" />
<ErrorNote error={r.error} />
{#if disk?.state === "ready"}
	<List>
		<Fact label="Size" value={bytes(filled?.size ?? disk.size)} />
		{#if filled}
			<Fact label="Used" value={bytes(filled.used)} />
			<Fact label="Left" value={bytes(Math.max(0, filled.size - filled.used))} />
		{/if}
	</List>
{:else if disk && needsAnswer(disk)}
	<div class={cn(box, "grid gap-3 p-4")}>
		<h2 class="font-medium">{diskTitle(disk)}</h2>
		<DiskQuestion {disk} ondone={() => r.refresh()} />
	</div>
{:else if disk?.state === "absent"}
	<Notice level="warn" title="No data disk found">Apps can't run without one.</Notice>
{:else if disk}
	<Notice level="warn" title="The data disk didn't start">
		Apps can't run. <a href="/system/" class="underline underline-offset-4">Restart the node</a>. If that doesn't help, the
		disk needs replacing.
	</Notice>
{/if}
