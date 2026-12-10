<!-- The data disk: in use, missing, or waiting for the owner to keep or erase what's on it. -->
<script lang="ts">
	import DiskQuestion from "#lib/components/DiskQuestion.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import { diskTitle, needsAnswer } from "#lib/disk.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { DiskStatus } from "#lib/types.ts"

	const DISK_NOTES: Partial<Record<DiskStatus["state"], string>> = {
		ready: "In use for models, images and outputs.",
		absent: "No NVMe found. The console and updates still work, but apps can't run.",
		unmounted: "The disk is there but didn't mount, so apps can't run. Restart the node. If that doesn't help, it needs service.",
	}

	const r = resource<DiskStatus>("/api/v1/disk")
	const status = $derived(r.data)
</script>

<Panel id="disk" title={status && needsAnswer(status) ? diskTitle(status) : "Data disk"}>
	<ErrorNote error={r.error} />
	{#if status && !needsAnswer(status)}<Muted>{DISK_NOTES[status.state]}</Muted>{/if}
	{#if status && needsAnswer(status)}<DiskQuestion disk={status} ondone={() => r.refresh()} />{/if}
</Panel>
