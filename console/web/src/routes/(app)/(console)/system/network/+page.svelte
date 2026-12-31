<!-- Network: a row for each of the node's ports. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { networkSummary } from "#lib/labels.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { NETWORK } from "#lib/state/network.svelte.ts"
	import { cable } from "#lib/system.ts"
	import type { NetworkStatus } from "#lib/types.ts"

	const r = resource<NetworkStatus>(NETWORK)
	const ports = $derived(r.data?.ports.filter((port) => port.interface) ?? [])
</script>

<PageHead title="Network" />
<ErrorNote error={r.error} />
{#if r.data?.problem}<Notice level="warn" title="Saved settings not in use">{r.data.problem}</Notice>{/if}
{#if ports.length}
	<List>
		{#each ports as port (port.id)}
			<ListRow
				name={port.label}
				sub="{cable(port)} · {networkSummary(port.saved)}"
				value={port.addresses[0]?.split("/")[0]}
				href="/system/network/{encodeURIComponent(port.id)}/"
			/>
		{/each}
	</List>
{:else if r.data}
	<Empty title="No network ports" />
{/if}
