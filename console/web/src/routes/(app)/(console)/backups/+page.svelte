<!-- Backups: the key, where they go, the schedule, the last one, and the list, with check and restore. What the node
     keeps of them comes with the page and by events (a job starting or ending); while one runs, its progress is asked
     for every 2 s, since bytes sent aren't an event. -->
<script lang="ts">
	import BackupList from "#lib/components/backups/BackupList.svelte"
	import DestinationPanel from "#lib/components/backups/DestinationPanel.svelte"
	import KeyPanel from "#lib/components/backups/KeyPanel.svelte"
	import LastPanel from "#lib/components/backups/LastPanel.svelte"
	import Restoring from "#lib/components/backups/Restoring.svelte"
	import SchedulePanel from "#lib/components/backups/SchedulePanel.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import type { Backups } from "#lib/backups.ts"
	import { when } from "#lib/format.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title } from "#lib/state/node.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import type { Job } from "#lib/types.ts"

	const backups = resource<Backups>("/api/v1/backups")
	let restoring = $state<Job | null>(null)
	let listVersion = $state(0)
	const current = $derived(backups.data ?? null)
	const ready = $derived(Boolean(current?.key && current?.destination))
	const running = $derived(Boolean(current?.running))
	// A restore follows itself, without a session to lean on.
	$effect(() => {
		if (running && !restoring) return every(() => backups.refresh(), 2_000)
	})
	const take = (next: Backups) => backups.set(next)
</script>

<svelte:head><title>{title("Backups")}</title></svelte:head>

{#if restoring}
	<Restoring job={restoring} />
{:else}
	<PageTitle hint="Everything that makes this node what it is, encrypted with a key only you keep.">Backups</PageTitle>
	<ErrorNote error={backups.error} />
	{#if current && !current.key && !current.destination}<Muted>To restore a backup, choose where it is.</Muted>{/if}
	{#if current?.restored}
		{@const restored = current.restored}
		{@const skipped = restored.skipped ?? []}
		<Notice level="good" title="Restored from {restored.unit ?? 'a backup'}">
			Backup of {when(restored.created)}, restored {when(restored.asked)}.{#if skipped.length > 0}{" "}Not taken: {skipped.join("; ")}.{/if}
		</Notice>
	{/if}
	{#if current}
		<div class="grid items-start gap-4 md:grid-cols-2">
			<KeyPanel backups={current} onchange={take} />
			<DestinationPanel
				backups={current}
				onchange={(next) => {
					take(next)
					listVersion++
				}}
			/>
			<SchedulePanel backups={current} {ready} onchange={take} />
			<LastPanel
				backups={current}
				{ready}
				onran={() => {
					void backups.refresh()
					listVersion++
				}}
			/>
		</div>
	{/if}
	{#if current?.destination}
		<BackupList
			version={listVersion}
			backups={current}
			onrestoring={(job) => (restoring = job)}
			onchecking={() => void backups.refresh()}
		/>
	{/if}
{/if}
