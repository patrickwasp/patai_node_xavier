<!-- What an app runs: each service with its state, how long it's been up, its memory and image, and what it printed. -->
<script lang="ts">
	import { page } from "$app/state"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import StateText from "#lib/components/list/StateText.svelte"
	import { SERVICE_STATES, serviceTitle, sharedWith, STATUS, stacksOf } from "#lib/apps.ts"
	import { bytes, capitalise, duration } from "#lib/format.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadService, WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const name = $derived(page.params.app ?? "")
	const info = $derived(status.data)
	const app = $derived(info?.apps.find((item) => item.name === name))

	function line(service: WorkloadService): string {
		const health = service.state === "running" ? (service.healthy === false ? "not answering" : "answering") : null
		const up = service.started_at ? (Date.now() - Date.parse(service.started_at)) / 1000 : null
		const memory = [service.memory !== null && bytes(service.memory), service.gpu_memory ? `${bytes(service.gpu_memory)} GPU` : null]
		return [
			`${SERVICE_STATES[service.state] ?? capitalise(service.state)}${health ? `, ${health}` : ""}`,
			up && up > 0 && service.state === "running" ? `up ${duration(up)}` : null,
			memory.filter(Boolean).join(" + ") || null,
			service.restarts > 0 ? `${service.restarts} restarts` : null,
		]
			.filter(Boolean)
			.join(" · ")
	}
</script>

{#if app && info}
	<SubHead {name} app={app.title} title="Services" />
	<List>
		{#each stacksOf(app, info) as stack (stack.name)}
			{@const others = sharedWith(app, stack.name, info)}
			{#each stack.services.length ? stack.services : [null] as service, i (i)}
				<ListRow href="/logs/?source=output&app={encodeURIComponent(stack.name)}" name={serviceTitle(app, stack.name, info.stacks)}>
					{#snippet sub()}
						<span class="grid">
							{#if service}
								<StateText level={service.state === "running" && service.healthy !== false ? "unknown" : "warn"} text={line(service)} />
								<span class="font-mono break-all">{service.image}</span>
							{:else}
								<span>Not started</span>
							{/if}
							{#if others.length}<span>Shared with {others.join(", ")}</span>{/if}
						</span>
					{/snippet}
				</ListRow>
			{/each}
		{/each}
	</List>
	<Note>Each opens what it printed, on Logs.</Note>
{/if}
