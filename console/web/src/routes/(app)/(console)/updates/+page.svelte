<!-- Releases: what's running, new ones from the channel or a file, the install under way, a restart into one that's
     waiting, and every install so far. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Rollbacks from "#lib/components/status/Rollbacks.svelte"
	import { Restart } from "#lib/components/system/restart.svelte.ts"
	import RestartButton from "#lib/components/system/RestartButton.svelte"
	import Restarting from "#lib/components/system/Restarting.svelte"
	import Channel from "#lib/components/updates/Channel.svelte"
	import FromFile from "#lib/components/updates/FromFile.svelte"
	import History from "#lib/components/updates/History.svelte"
	import Installing from "#lib/components/updates/Installing.svelte"
	import NewReleases from "#lib/components/updates/NewReleases.svelte"
	import Releases from "#lib/components/updates/Releases.svelte"
	import { readStatus } from "#lib/report.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { identity, title } from "#lib/state/node.svelte.ts"
	import type { Updates } from "#lib/types.ts"

	const r = resource<Updates>("/api/v1/updates")
	const raw = resource<unknown>("/api/v1/status")
	const updates = $derived(r.data)
	const release = $derived(identity().data?.release ?? "")
	const report = $derived(raw.data === undefined ? null : readStatus(raw.data).report)
	const waiting = $derived(updates?.slots.find((slot) => slot.primary && !slot.booted))
	const reload = () => r.refresh()
	const restart = new Restart()
	$effect(() => () => restart.dispose())
</script>

<svelte:head><title>{title("Updates")}</title></svelte:head>

<PageTitle>Updates</PageTitle>
{#if restart.restarting}
	<Restarting slow={restart.slow}>About two minutes. This page carries on by itself.</Restarting>
{/if}
<ErrorNote error={r.error} />
<ErrorNote error={restart.error} />
{#if updates?.installing}<Installing {updates} />{/if}
{#if updates && !updates.busy && waiting}
	<Notice level="good" title="{waiting.version || 'A new release'} is installed">
		<div class="grid justify-items-start gap-3">
			<p>Starts at the next restart. If it fails, the node goes back to {release}.</p>
			<RestartButton
				label="Restart now"
				title="Restart into the new release?"
				variant="default"
				onconfirm={() => void restart.restart()}
			>
				Apps stop, and the console is away for about two minutes.
			</RestartButton>
		</div>
	</Notice>
{/if}
{#if updates}
	<div class="grid items-start gap-4 md:grid-cols-2">
		<Releases {updates} {release} />
		<NewReleases {updates} {reload} {release} />
		<Channel {updates} {reload} />
		<FromFile {updates} {reload} {release} />
		{#if report}<Rollbacks {report} wide />{/if}
	</div>
	<History {updates} />
{/if}
