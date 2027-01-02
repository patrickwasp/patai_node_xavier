<!-- System: a row for each thing about the node, with its value now, opening a page of its own (patai_docs
     design/node-ui/system-plan.md). A restart, a rename or a shutdown covers the page until the node is back. -->
<script lang="ts">
	import Confirm from "#lib/components/Confirm.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import RenameDialog from "#lib/components/system/RenameDialog.svelte"
	import Renaming from "#lib/components/system/Renaming.svelte"
	import { Restart } from "#lib/components/system/restart.svelte.ts"
	import Restarting from "#lib/components/system/Restarting.svelte"
	import SettingRow from "#lib/components/system/SettingRow.svelte"
	import { Shutdown } from "#lib/components/system/shutdown.svelte.ts"
	import ShuttingDown from "#lib/components/system/ShuttingDown.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { NETWORK } from "#lib/state/network.svelte.ts"
	import { has, identity } from "#lib/state/node.svelte.ts"
	import { dataDisk } from "#lib/report.ts"
	import { clockLine, diskLine, domainLine, networkLine, powerLine, tailscaleLine } from "#lib/system.ts"
	import type {
		CertificateStatus,
		ClockStatus,
		DiskStatus,
		DomainStatus,
		NetworkStatus,
		PowerStatus,
		TailscaleStatus,
	} from "#lib/types.ts"

	const node = $derived(identity().data)
	const network = resource<NetworkStatus>(NETWORK)
	const tailscale = resource<TailscaleStatus>("/api/v1/tailscale")
	const domain = resource<DomainStatus>("/api/v1/domain")
	const certificate = resource<CertificateStatus>("/api/v1/certificate")
	const clock = resource<ClockStatus>("/api/v1/clock")
	const zone = resource<{ zone: string }>("/api/v1/zone")
	const power = has("power-mode") ? resource<PowerStatus>("/api/v1/power-mode") : null
	const disk = resource<DiskStatus>("/api/v1/disk")
	const status = resource<unknown>("/api/v1/status")

	const restart = new Restart()
	const shutdown = new Shutdown()
	let asking = $state<"rename" | "restart" | "shutdown" | null>(null)
	let renamingTo = $state<string | null>(null)
	const only = (what: typeof asking) => (open: boolean) => (asking = open ? what : null)
</script>

{#snippet renaming()}<Renaming name={renamingTo ?? ""} />{/snippet}

<PageHead title="System" />
<Restarting {restart} children={renamingTo ? renaming : undefined} />
<ShuttingDown {shutdown} />

<Section title="This node">
	<List>
		<ListRow name="Name" sub={node ? `${node.name} · ${node.name}.local` : null} onclick={() => (asking = "rename")} />
		<ListRow name="About" sub={node?.release} href="/system/about/" />
	</List>
</Section>
<Section title="Connections">
	<List>
		<SettingRow name="Network" href="/system/network/" line={networkLine(network.data)} error={network.error} />
		<SettingRow name="Remote access" href="/system/remote/" line={tailscaleLine(tailscale.data)} error={tailscale.error} />
		<SettingRow
			name="Your own name"
			href="/system/domain/"
			line={domainLine(domain.data, certificate.data)}
			error={domain.error ?? certificate.error}
		/>
	</List>
</Section>
<Section title="Settings">
	<List>
		<SettingRow name="Clock" href="/system/clock/" line={clockLine(clock.data, zone.data?.zone)} error={clock.error} />
		{#if power}<SettingRow name="Power mode" href="/system/power/" line={powerLine(power.data)} error={power.error} />{/if}
		<SettingRow name="Data disk" href="/system/disk/" line={diskLine(disk.data, dataDisk(status.data))} error={disk.error} />
	</List>
</Section>
<Section title="Power">
	<List>
		<ListRow name="Restart" onclick={() => (asking = "restart")} />
		<ListRow name="Shut down" onclick={() => (asking = "shutdown")} />
	</List>
</Section>
<List class="mt-4">
	<ListRow name="Factory reset" href="/system/reset/" />
</List>

<RenameDialog
	bind:open={() => asking === "rename", only("rename")}
	onrenamed={(name, job) => {
		renamingTo = name
		void restart.follow(job)
	}}
/>
<Confirm
	bind:open={() => asking === "restart", only("restart")}
	title="Restart the node?"
	action="Restart"
	destructive
	onconfirm={() => {
		renamingTo = null
		void restart.restart()
	}}
>
	Apps stop for about two minutes.
</Confirm>
<Confirm
	bind:open={() => asking === "shutdown", only("shutdown")}
	title="Shut the node down?"
	action="Shut down"
	destructive
	onconfirm={() => void shutdown.shutdown()}
>
	{has("power-off")
		? "Its power button starts it again."
		: "This page says when to unplug it. Left plugged in, it starts again after about two minutes."}
</Confirm>
