<!-- What the channel offers: up to date, available, installed and waiting, or tried before and gone back from. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { when } from "#lib/format.ts"
	import { JobRun } from "#lib/state/work.svelte.ts"
	import type { Updates } from "#lib/types.ts"
	import { checkShown } from "#lib/updates.ts"

	let { updates, reload, release }: { updates: Updates; reload: () => Promise<void>; release: string } = $props()
	const run = new JobRun(() => void reload())
	$effect(() => () => run.dispose())

	const check = $derived(updates.check)
	const shown = $derived(checkShown(updates.channel, check))
	const offered = $derived(updates.channel && check?.offered && check.offered !== release ? check.offered : null)
	const installed = $derived(updates.slots.some((slot) => slot.primary && !slot.booted && slot.version === offered))
	const tried = $derived(offered !== null && offered === updates.tried && !installed)
	const working = $derived(run.busy || updates.busy)
</script>

<Panel title="New releases">
	{#if shown.kind === "no-channel"}<Muted>No update channel set.</Muted>{/if}
	{#if shown.kind === "unchecked"}<Muted>Not checked yet.</Muted>{/if}
	{#if shown.kind === "failed"}<Notice level="warn" title="The last check didn't work">{shown.detail}</Notice>{/if}
	{#if shown.kind === "ok" && !offered}<Muted>This node is up to date.</Muted>{/if}
	{#if offered && installed}<Muted>{offered} is installed and waiting for a restart.</Muted>{/if}
	{#if offered && !installed && !tried}<p><span class="font-medium">{offered}</span> is available.</p>{/if}
	{#if tried}
		<Notice level="warn" title="{offered} was installed before and didn't stay">
			This node went back from it, so it won't install it by itself again.
		</Notice>
	{/if}
	<ErrorNote error={run.error} />
	{#if run.job?.state === "failed"}<ErrorNote error={run.job.result || "That didn't work."} />{/if}
	{#if updates.channel}
		<div class="flex flex-wrap items-center gap-x-3 gap-y-2">
			{#if offered && !installed}
				<Button disabled={working} onclick={() => run.start("/api/v1/updates/install", { version: offered })}>
					{tried ? "Install it again" : `Install ${offered}`}
				</Button>
			{/if}
			<Button variant="outline" disabled={working} onclick={() => run.start("/api/v1/updates/check")}>
				{#if run.busy && !updates.installing}<Spinner class="size-4" />{/if}
				Check now
			</Button>
			{#if check?.time}<span class="text-xs text-muted-foreground">Last checked {when(check.time)}</span>{/if}
		</div>
	{/if}
</Panel>
