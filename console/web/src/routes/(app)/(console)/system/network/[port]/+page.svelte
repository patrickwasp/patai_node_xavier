<!-- One network port: its addresses, how it gets them, and changing that. The node tries a change and goes back unless
     it's kept (the banner over every page). -->
<script lang="ts">
	import { page } from "$app/state"
	import { untrack } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import EditPort from "#lib/components/system/EditPort.svelte"
	import { networkSummary } from "#lib/labels.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { NETWORK, reachedThrough } from "#lib/state/network.svelte.ts"
	import { cable } from "#lib/system.ts"
	import type { NetworkStatus } from "#lib/types.ts"

	const id = untrack(() => page.params.port ?? "")
	const r = resource<NetworkStatus>(NETWORK)
	const port = $derived(r.data?.ports.find((each) => each.id === id && each.interface))
	const trying = $derived(r.data?.trial?.port === id ? r.data.trial : null)
	const here = $derived(!!r.data?.via && !!port && reachedThrough(port, r.data.via))
	let editing = $state(false)
</script>

<PageHead title={port?.label ?? "Port"} />
<ErrorNote error={r.error} />
{#if port && r.data}
	<List>
		<Fact label="Cable" value={cable(port)} />
		<ListRow
			name="Address"
			sub={networkSummary(trying ? trying.setting : port.saved)}
			disabled={r.data.trial !== null}
			onclick={() => (editing = true)}
		/>
	</List>
	<Section title="In use" note={here ? "You're reaching the node through this port." : undefined}>
		<List>
			{#each port.addresses as address (address)}<Fact label="Address" value={address} mono />{/each}
			{#if port.addresses.length === 0}
				<Fact label="Address" value={port.link_local ? `${port.link_local} (this network only)` : "None"} mono={!!port.link_local} />
			{/if}
			<Fact label="Gateway" value={port.gateway || "None"} mono={!!port.gateway} />
			<Fact label="DNS" value={port.dns.join(" ") || "None"} mono={port.dns.length > 0} />
		</List>
	</Section>
	<Section title="Hardware">
		<List>
			<Fact label="Connector" value={port.connector} />
			<Fact label="MAC address" value={port.mac} mono />
		</List>
	</Section>
	{#if editing}<EditPort {port} trialSeconds={r.data.trial_s} {here} bind:open={editing} />{/if}
{:else if r.data}
	<Empty title="No such port" />
{/if}
