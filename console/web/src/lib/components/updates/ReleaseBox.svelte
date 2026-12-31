<!-- The node's release: the one thing that's happening or waiting (lib/updates.ts), with the button it needs, then the
     release running and the one a rollback would go to. It keeps its place and shape as the state changes. -->
<script lang="ts">
	import { onDestroy } from "svelte"
	import Confirm from "#lib/components/Confirm.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { box } from "#lib/components/list/box.ts"
	import Fact from "#lib/components/list/Fact.svelte"
	import StateText from "#lib/components/list/StateText.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import type { Restart } from "#lib/components/system/restart.svelte.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { when } from "#lib/format.ts"
	import { JobRun } from "#lib/state/work.svelte.ts"
	import type { Updates } from "#lib/types.ts"
	import { previousRelease, releaseState } from "#lib/updates.ts"

	let {
		updates,
		release,
		restart,
		reload,
	}: { updates: Updates; release: string; restart: Restart; reload: () => Promise<void> } = $props()
	const run = new JobRun(() => void reload())
	onDestroy(() => run.dispose())
	let asking = $state(false)

	const now = $derived(releaseState(updates, release))
	const working = $derived(run.busy || updates.busy)
	const checked = $derived(updates.check?.time ? `Checked ${when(updates.check.time)}` : null)
	const failed = $derived(run.job?.state === "failed" ? run.job.result || "That didn't work." : null)
	const title = $derived.by(() => {
		switch (now.kind) {
			case "installing":
				return `Installing ${now.version ?? "an update"}`
			case "waiting":
				return `${now.version || "A new release"} is installed`
			case "offered":
				return `${now.version} is ready`
			case "current":
				return "Up to date"
			case "failed":
				return "Couldn't check for updates"
			case "unchecked":
				return "Not checked yet"
			case "no-channel":
				return "No update channel"
		}
	})
</script>

<ErrorNote error={run.error ?? failed} />
<div class={box}>
	<div class="grid min-h-20 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 px-4 py-3">
		<div class="grid gap-0.5" role="status">
			<p class="text-lg leading-snug font-semibold tracking-tight">{title}</p>
			<p class="text-xs text-muted-foreground">
				{#if now.kind === "installing"}{now.step || "Starting"}
				{:else if now.kind === "waiting"}Starts at the next restart. If it fails, {release} comes back.
				{:else if now.kind === "offered" && now.tried}<StateText level="warn" text="The node went back from it before" />
				{:else if now.kind === "failed"}<StateText level="warn" text={now.detail || "The channel didn't answer"} />
				{:else if now.kind === "no-channel"}Install releases from a file, or set a channel.
				{:else}{checked}{/if}
			</p>
		</div>
		{#if now.kind === "waiting"}
			<Button size="lg" onclick={() => (asking = true)}>Restart</Button>
		{:else if now.kind === "offered"}
			<Button size="lg" disabled={working} onclick={() => run.start("/api/v1/updates/install", { version: now.version })}>
				{now.tried ? "Try again" : "Install"}
			</Button>
		{:else if now.kind !== "installing" && now.kind !== "no-channel"}
			<Button size="lg" variant="outline" disabled={working} onclick={() => run.start("/api/v1/updates/check")}>
				{#if run.busy}<Spinner class="size-4" />{/if}Check now
			</Button>
		{/if}
		{#if now.kind === "installing"}
			<div class="col-span-2"><ProgressBar percent={now.percent} label="How far the install has got" /></div>
		{/if}
	</div>
	<div class="border-t">
		<Fact label="Running" value={release} />
		<Fact label="The one before" value={previousRelease(updates) ?? "None"} />
	</div>
</div>
<Confirm
	bind:open={asking}
	title="Restart into {now.kind === 'waiting' ? now.version : 'the new release'}?"
	action="Restart"
	destructive
	onconfirm={() => void restart.restart()}
>
	Apps stop for about two minutes.
</Confirm>
