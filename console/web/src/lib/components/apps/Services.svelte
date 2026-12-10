<!-- The services an app runs, each with its state, health and memory. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import { serviceTitle, stacksOf } from "#lib/apps.ts"
	import type { App, WorkloadStack, WorkloadStatus } from "#lib/types.ts"
	import ServiceRow from "./ServiceRow.svelte"

	let { app, info }: { app: App; info: WorkloadStatus } = $props()
	const stacks = $derived(stacksOf(app, info))

	/** A service runs once for every app that needs it. */
	function noteFor(stack: WorkloadStack): string | undefined {
		const others = info.apps.filter((other) => other.on && other.name !== app.name && other.running.includes(stack.name))
		return others.length > 0 ? `Also for ${others.map((other) => other.title).join(", ")}` : undefined
	}
</script>

{#if stacks.length === 0}
	<Muted>None.</Muted>
{:else if stacks.every((stack) => stack.services.length === 0)}
	<Muted>The data disk isn't in use, so nothing runs.</Muted>
{:else}
	<ul class="grid divide-y">
		{#each stacks as stack (stack.name)}
			{@const note = noteFor(stack)}
			{#each stack.services as service (service.name)}
				<ServiceRow app={stack.name} title={serviceTitle(app, stack.name, info.stacks)} {note} {service} />
			{/each}
		{/each}
	</ul>
{/if}
