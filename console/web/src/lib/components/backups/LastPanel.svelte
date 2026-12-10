<!-- The last backup, or the one running now with how far it's got, and Run now. -->
<script lang="ts">
	import Play from "@lucide/svelte/icons/play"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import Row from "#lib/components/Row.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { type Backups, PHASES } from "#lib/backups.ts"
	import { bytes, when } from "#lib/format.ts"
	import { plainError, startJob } from "#lib/state/api.ts"
	import { tones } from "#lib/tones.ts"

	let { backups, ready, onran }: { backups: Backups; ready: boolean; onran: () => void } = $props()
	let error = $state<string | null>(null)
	let busy = $state(false)
	const running = $derived(backups.running)
	const last = $derived(backups.last)

	async function runNow() {
		busy = true
		error = null
		try {
			await startJob("/api/v1/backups/run")
			onran()
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}
</script>

{#snippet run()}
	<Button size="sm" disabled={!ready || busy || Boolean(running)} onclick={runNow}>
		<Play aria-hidden="true" />
		Run now
	</Button>
{/snippet}

<Panel title="Last backup" action={run}>
	<ErrorNote {error} />
	{#if running}
		<div class="grid gap-1.5">
			<p class="text-sm">{PHASES[running.phase] ?? running.phase}{running.bytes > 0 ? ` · ${bytes(running.bytes)}` : ""}</p>
			{#if running.size}<ProgressBar percent={(running.bytes / running.size) * 100} label="Backup" />{:else}<Spinner />{/if}
		</div>
	{/if}
	{#if !running && !last}<Muted>None yet.</Muted>{/if}
	{#if !running && last}
		<dl class="grid gap-1.5">
			<Row label="When">{when(last.updated_at)}</Row>
			<Row label="Result">
				<span class={last.state === "failed" ? tones.bad.text : ""}>{last.state === "failed" ? "Failed" : "Done"}</span>
			</Row>
			{#if last.state === "failed"}
				<p class="font-mono text-xs wrap-anywhere text-muted-foreground">{last.result}</p>
			{/if}
			{#if last.state === "failed" && backups.last_good}<Row label="Last good">{when(backups.last_good)}</Row>{/if}
		</dl>
	{/if}
</Panel>
