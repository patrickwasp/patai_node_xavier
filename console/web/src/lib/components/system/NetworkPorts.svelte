<!-- The node's network ports, a panel each, and saved settings it couldn't use. The first panel is #network. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { NETWORK } from "#lib/state/network.svelte.ts"
	import type { NetworkStatus } from "#lib/types.ts"
	import PortPanel from "./PortPanel.svelte"

	const r = resource<NetworkStatus>(NETWORK)
	const status = $derived(r.data)
</script>

{#if !status}
	<Panel title="Network">
		{#if r.error}<ErrorNote error={r.error} />{:else}<Muted>Looking at the ports…</Muted>{/if}
	</Panel>
{:else}
	{#if status.problem}
		<Notice level="warn" title="Saved settings not in use" class="md:col-span-2">{status.problem}</Notice>
	{/if}
	{#each status.ports as port, index (port.id)}
		<PortPanel {port} {status} first={index === 0} />
	{/each}
{/if}
