<!-- One network port: its cable, setting and addresses. The first port is where a link to the node's network lands. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { networkSummary } from "#lib/labels.ts"
	import { reachedThrough } from "#lib/state/network.svelte.ts"
	import { cable } from "#lib/system.ts"
	import type { NetworkPort, NetworkStatus } from "#lib/types.ts"
	import EditPort from "./EditPort.svelte"

	let { port, status, first }: { port: NetworkPort; status: NetworkStatus; first: boolean } = $props()
	let editing = $state(false)
	const trying = $derived(status.trial?.port === port.id ? status.trial : null)
	const here = $derived(status.via !== "" && reachedThrough(port, status.via))
</script>

<Panel id={first ? "network" : `port-${port.id}`}>
	{#snippet title()}{port.label}{" "}<span class="font-normal text-muted-foreground">({port.connector})</span>{/snippet}
	{#snippet action()}
		{#if port.interface}
			<Button variant="outline" size="sm" onclick={() => (editing = true)} disabled={status.trial !== null}>Change</Button>
		{/if}
	{/snippet}
	{#if !port.interface}
		<Muted>This node doesn't have this port.</Muted>
	{:else}
		<dl class="grid gap-1.5">
			<Row label="Cable">{cable(port)}</Row>
			<Row label="Set to">{networkSummary(trying ? trying.setting : port.saved)}</Row>
			<Row label="Address">
				{#if port.addresses.length > 0}
					<span class="font-mono text-sm">{port.addresses.join(" ")}</span>
				{:else if port.link_local}
					<span class="font-mono text-sm">{port.link_local} (link-local only)</span>
				{:else}
					None
				{/if}
			</Row>
			{#if port.gateway}<Row label="Gateway"><span class="font-mono text-sm">{port.gateway}</span></Row>{/if}
			{#if port.dns.length > 0}<Row label="DNS"><span class="font-mono text-sm">{port.dns.join(" ")}</span></Row>{/if}
			<Row label="MAC"><span class="font-mono text-xs">{port.mac}</span></Row>
		</dl>
	{/if}
	{#if here}<Muted>You're connected to the node through this port.</Muted>{/if}
	{#if trying}<Muted>A change is being tried on this port. Keep it or undo it at the top of the page.</Muted>{/if}
	{#if editing}<EditPort {port} trialSeconds={status.trial_s} {here} bind:open={editing} />{/if}
</Panel>
