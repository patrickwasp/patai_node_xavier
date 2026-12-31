<!-- The last backup, or the one running now with how far it's got, and Back up now. It keeps its place and shape from one
     to the other. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { box } from "#lib/components/list/box.ts"
	import StateText from "#lib/components/list/StateText.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { type Backups, PHASES } from "#lib/backups.ts"
	import { bytes, sentence, when } from "#lib/format.ts"
	import { startJob } from "#lib/state/api.ts"
	import { Submit } from "#lib/state/work.svelte.ts"
	import { cn } from "#lib/utils.ts"

	let { backups, ready, onran }: { backups: Backups; ready: boolean; onran: () => void } = $props()
	const start = new Submit(async () => {})
	const running = $derived(backups.running)
	const last = $derived(backups.last)
	const failed = $derived(last?.state === "failed")
	const title = $derived(running ? "Backing up" : failed ? "The last backup failed" : last ? "Backed up" : "No backup yet")
</script>

<ErrorNote error={start.error} />
<div class={cn(box, "grid min-h-20 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 px-4 py-3")}>
	<div class="grid gap-0.5" role="status">
		<p class="text-lg leading-snug font-semibold tracking-tight">{title}</p>
		<p class="text-xs text-muted-foreground">
			{#if running}
				{PHASES[running.phase] ?? running.phase}{running.bytes > 0 ? ` · ${bytes(running.bytes)}` : ""}{running.size ? ` of ${bytes(running.size)}` : ""}
			{:else if failed}
				<StateText level="warn" text={when(last?.updated_at) ?? "No date"} />{backups.last_good ? ` · Last good one ${when(backups.last_good)}` : " · None has worked yet"}
			{:else if last}{when(last.updated_at)}
			{:else if !ready}Choose where they go and add a key.
			{:else if !backups.schedule.on}The schedule is off.
			{:else}The first is {backups.next ? when(backups.next) : "tonight"}.{/if}
		</p>
	</div>
	<Button
		size="lg"
		disabled={!ready || start.busy || Boolean(running)}
		onclick={() =>
			void start.run(async () => {
				await startJob("/api/v1/backups/run")
				onran()
			})}>Back up now</Button
	>
	{#if running}
		<div class="col-span-2"><ProgressBar percent={running.size ? (running.bytes / running.size) * 100 : 0} label="Backup" /></div>
	{:else if failed && last?.result}
		<p class="col-span-2 text-sm wrap-anywhere">{sentence(last.result)}</p>
	{/if}
</div>
