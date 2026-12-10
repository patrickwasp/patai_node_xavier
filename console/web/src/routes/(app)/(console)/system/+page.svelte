<!-- The node itself: its name, power, clock, certificate, network, remote access, data disk, a factory reset and its
     recent jobs. A restart, a rename or a shutdown covers the page until the node is back. -->
<script lang="ts">
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import CertificatePanel from "#lib/components/system/CertificatePanel.svelte"
	import ClockPanel from "#lib/components/system/ClockPanel.svelte"
	import DataDisk from "#lib/components/system/DataDisk.svelte"
	import FactoryReset from "#lib/components/system/FactoryReset.svelte"
	import NetworkPorts from "#lib/components/system/NetworkPorts.svelte"
	import PowerPanel from "#lib/components/system/PowerPanel.svelte"
	import RecentJobs from "#lib/components/system/RecentJobs.svelte"
	import RenameButton from "#lib/components/system/RenameButton.svelte"
	import Renaming from "#lib/components/system/Renaming.svelte"
	import { Restart } from "#lib/components/system/restart.svelte.ts"
	import Restarting from "#lib/components/system/Restarting.svelte"
	import Resetting from "#lib/components/system/Resetting.svelte"
	import { Shutdown } from "#lib/components/system/shutdown.svelte.ts"
	import ShuttingDown from "#lib/components/system/ShuttingDown.svelte"
	import TailscalePanel from "#lib/components/system/TailscalePanel.svelte"
	import { holdSignIn } from "#lib/state/api.ts"
	import { identity, title } from "#lib/state/node.svelte.ts"

	const node = $derived(identity().data)
	const restart = new Restart()
	const shutdown = new Shutdown()
	$effect(() => () => {
		restart.dispose()
		shutdown.dispose()
	})
	let claimCode = $state<string | null>(null)
	let renamingTo = $state<string | null>(null)
	// The node resets and comes back as someone else's: this page stays on the claim code, not the sign-in page.
	$effect(() => {
		if (claimCode) return holdSignIn()
	})
</script>

<svelte:head><title>{title("System")}</title></svelte:head>

<PageTitle>System</PageTitle>
{#if restart.restarting}
	<Restarting slow={restart.slow}>
		{#if renamingTo}<Renaming name={renamingTo} />{:else}About a minute. This page carries on by itself.{/if}
	</Restarting>
{/if}
{#if shutdown.stage}<ShuttingDown stage={shutdown.stage} since={shutdown.since} />{/if}
{#if claimCode}<Resetting code={claimCode} />{/if}
<div class="grid items-start gap-4 md:grid-cols-2">
	<Panel title="This node">
		{#snippet action()}
			<RenameButton
				onrenamed={(name, job) => {
					renamingTo = name
					void restart.follow(job)
				}}
			/>
		{/snippet}
		<dl class="grid gap-1.5">
			<Row label="Name">{node?.name}</Row>
			<Row label="Release">{node?.release}</Row>
		</dl>
		{#if node?.fingerprint}
			<div class="grid gap-1">
				<p class="text-muted-foreground">Certificate fingerprint</p>
				<code class="font-mono text-xs select-all">{node.fingerprint}</code>
			</div>
		{/if}
	</Panel>

	<PowerPanel
		onrestart={() => void restart.restart()}
		restartError={restart.error}
		onshutdown={() => void shutdown.shutdown()}
		shutdownError={shutdown.error}
	/>
	<ClockPanel />
	<CertificatePanel />
	<NetworkPorts />
	<TailscalePanel />
	<DataDisk />
	<FactoryReset onstarted={(code) => (claimCode = code)} />
</div>
<RecentJobs />
