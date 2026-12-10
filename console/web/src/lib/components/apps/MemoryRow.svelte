<!-- What an app's services need, by their measured peaks, against the memory kept for apps, in the app's order. -->
<script lang="ts">
	import Row from "#lib/components/Row.svelte"
	import { serviceTitle, stacksOf } from "#lib/apps.ts"
	import { bytes } from "#lib/format.ts"
	import type { App, WorkloadStatus } from "#lib/types.ts"

	let { app, info }: { app: App; info: WorkloadStatus } = $props()

	/** The measured peaks are in MiB. */
	const MIB = 1 << 20
	const size = (mib: number) => bytes(mib * MIB)

	const memory = $derived(info.memory)
	const parts = $derived.by(() => {
		const stacks = stacksOf(app, info)
		return Object.entries(memory?.services ?? {}).sort(
			([a], [b]) => stacks.findIndex((stack) => stack.name === a) - stacks.findIndex((stack) => stack.name === b),
		)
	})
	const total = $derived(parts.reduce((sum, [, mib]) => sum + mib, 0))
</script>

{#if memory}
	<Row label="Memory"
		>{`${size(total)} of ${size(memory.budget)}: `}{parts
			.map(([service, mib]) => `${serviceTitle(app, service, info.stacks)} ${size(mib)}`)
			.join(", ")}</Row
	>
{/if}
