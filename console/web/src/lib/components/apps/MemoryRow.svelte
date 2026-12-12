<!-- What an app's own services need, by their measured peaks, against the memory kept for apps, in the app's order,
	and the room reserved for its computer while that's on: "Computer, reserved". -->
<script lang="ts">
	import Row from "#lib/components/Row.svelte"
	import { appMemory, serviceTitle } from "#lib/apps.ts"
	import { bytes } from "#lib/format.ts"
	import type { App, WorkloadStatus } from "#lib/types.ts"

	let { app, info }: { app: App; info: WorkloadStatus } = $props()

	/** The measured peaks are in MiB. */
	const MIB = 1 << 20
	const size = (mib: number) => bytes(mib * MIB)

	const memory = $derived(info.memory)
	const own = $derived(appMemory(app, info))
	const parts = $derived(own?.parts ?? [])
	const total = $derived(own?.total ?? 0)
</script>

{#if memory}
	<Row label="Memory"
		>{`${size(total)} of ${size(memory.budget)}: `}{parts
			.map(([service, mib]) => `${serviceTitle(app, service, info.stacks)}${service in (memory.reserved ?? {}) ? ", reserved" : ""} ${size(mib)}`)
			.join(", ")}</Row
	>
{/if}
