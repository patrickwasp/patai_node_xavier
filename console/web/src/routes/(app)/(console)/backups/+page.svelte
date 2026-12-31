<!-- Backups: the last one, where they go, the key and the schedule, then the list, with check and restore. What the node
     keeps of them comes with the page and by events (a job starting or ending); while one runs, its progress is asked
     for every 2 s, since bytes sent aren't an event. -->
<script lang="ts">
	import BackupBox from "#lib/components/backups/BackupBox.svelte"
	import BackupList from "#lib/components/backups/BackupList.svelte"
	import DestinationRow from "#lib/components/backups/DestinationRow.svelte"
	import KeyRows from "#lib/components/backups/KeyRows.svelte"
	import Restoring from "#lib/components/backups/Restoring.svelte"
	import ScheduleRow from "#lib/components/backups/ScheduleRow.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import List from "#lib/components/list/List.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import type { Backups } from "#lib/backups.ts"
	import { when } from "#lib/format.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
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

{#if restoring}
	<Restoring job={restoring} />
{:else}
	<PageHead title="Backups" />
	<ErrorNote error={backups.error} />
	{#if current?.restored}
		{@const restored = current.restored}
		{@const skipped = restored.skipped ?? []}
		<Notice level="good" title="Restored from {restored.unit ?? 'a backup'}">
			The backup of {when(restored.created)}, {when(restored.asked)}.{#if skipped.length > 0}{" "}Not taken: {skipped.join("; ")}.{/if}
		</Notice>
	{/if}
	{#if current}
		<BackupBox
			backups={current}
			{ready}
			onran={() => {
				void backups.refresh()
				listVersion++
			}}
		/>
		<Section title="Settings">
			<List>
				<DestinationRow
					backups={current}
					onchange={(next) => {
						take(next)
						listVersion++
					}}
				/>
				<KeyRows backups={current} onchange={take} />
				<ScheduleRow backups={current} {ready} onchange={take} />
			</List>
		</Section>
		{#if current.destination}
			<BackupList
				version={listVersion}
				backups={current}
				onrestoring={(job) => (restoring = job)}
				onchecking={() => void backups.refresh()}
			/>
		{:else}
			<Section id="restore" title="Backups">
				<Empty title="No backups yet">To restore one, choose where it is.</Empty>
			</Section>
		{/if}
	{/if}
{/if}
