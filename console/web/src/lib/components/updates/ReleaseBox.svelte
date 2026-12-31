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
	import { sentence, when } from "#lib/format.ts"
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
	const install = (version: string) => run.start("/api/v1/updates/install", { version })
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

{#snippet check(size: "sm" | "lg")}
	<Button {size} variant="outline" disabled={working} onclick={() => run.start("/api/v1/updates/check")}>
		{#if run.busy}<Spinner class="size-4" />{/if}{size === "lg" ? "Check now" : "Check"}
	</Button>
{/snippet}

<ErrorNote error={run.error ?? failed} />
<div class={box}>
	<div class="grid min-h-20 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 px-4 py-3">
		<div class="grid gap-0.5" role="status">
			<p class="text-lg leading-snug font-semibold tracking-tight">{title}</p>
			<p class="text-xs text-muted-foreground">
				{#if now.kind === "installing"}{now.step || "Starting"}
				{:else if now.kind === "waiting"}Starts at the next restart. If it fails, {release} comes back.
				{:else if now.kind === "offered" && now.tried}<StateText level="warn" text="The node went back from it before" />
				{:else if now.kind === "offered" && now.failed !== null}<StateText level="warn" text={sentence(now.failed || "The last try didn't work")} />
				{:else if now.kind === "failed"}<StateText level="warn" text={sentence(now.detail || "The channel didn't answer")} />
					{now.worked ? `Last worked ${when(now.worked)}.` : "It hasn't worked yet."}
				{:else if now.kind === "no-channel"}Install releases from a file, or set a channel.
				{:else if now.kind !== "offered"}{checked}{/if}
			</p>
		</div>
		{#if now.kind === "waiting"}
			<Button size="lg" onclick={() => (asking = true)}>Restart</Button>
		{:else if now.kind === "offered"}
			<Button size="lg" disabled={working} onclick={() => install(now.version)}>
				{now.tried ? "Try again" : "Install"}
			</Button>
		{:else if now.kind !== "installing" && now.kind !== "no-channel"}
			{@render check("lg")}
		{/if}
		{#if now.kind === "installing"}
			<div class="col-span-2"><ProgressBar percent={now.percent} label="How far the install has got" /></div>
		{/if}
	</div>
	<div class="border-t">
		<!-- Often a later one, but going back is a channel naming an earlier release. -->
		{#if now.kind === "waiting" && now.other}
			{@const other = now.other}
			<Fact label="On the channel" value={other}>
				{#snippet end()}<Button size="sm" variant="outline" disabled={working} onclick={() => install(other)}>Install</Button>{/snippet}
			</Fact>
		{/if}
		<!-- Beside the big button where there's one, so a look is never out of reach. -->
		{#if updates.channel && (now.kind === "waiting" || now.kind === "offered")}
			<Fact label="Last check">
				{#if now.kind === "waiting" && now.failed !== null}
					<StateText level="warn" text={sentence(now.failed || "It didn't work")} />
				{/if}
				{updates.check?.time ? when(updates.check.time) : "Never"}
				{#snippet end()}{@render check("sm")}{/snippet}
			</Fact>
		{/if}
		<Fact label="Running" value={release} />
		<!-- A new release takes the other copy, so from its install on there's no earlier one to go back to. -->
		{#if now.kind !== "installing" && now.kind !== "waiting"}
			<Fact label="The one before" value={previousRelease(updates) ?? "None"} />
		{/if}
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
