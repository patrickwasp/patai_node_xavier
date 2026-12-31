<!-- Updates: the node's release and the one thing to do about it, then where releases come from, installing one from a
     file, and every install so far. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { Restart } from "#lib/components/system/restart.svelte.ts"
	import Restarting from "#lib/components/system/Restarting.svelte"
	import Channel from "#lib/components/updates/Channel.svelte"
	import FromFile from "#lib/components/updates/FromFile.svelte"
	import History from "#lib/components/updates/History.svelte"
	import ReleaseBox from "#lib/components/updates/ReleaseBox.svelte"
	import { when } from "#lib/format.ts"
	import { readStatus } from "#lib/report.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import type { Updates } from "#lib/types.ts"

	const r = resource<Updates>("/api/v1/updates")
	const raw = resource<unknown>("/api/v1/status")
	const updates = $derived(r.data)
	const release = $derived(identity().data?.release ?? "")
	const rollbacks = $derived((raw.data === undefined ? null : readStatus(raw.data).report)?.rollbacks ?? [])
	const reload = () => r.refresh()
	const restart = new Restart()
</script>

<PageHead title="Updates" />
<Restarting {restart}>About two minutes. This page carries on by itself.</Restarting>
<ErrorNote error={r.error} />
{#if updates}
	<ReleaseBox {updates} {release} {restart} {reload} />
	<Channel {updates} {reload} />
	<FromFile {updates} {release} {reload} />
	{#if rollbacks.length > 0}
		<Section title="Went back from">
			<List>
				{#each rollbacks as rollback, index (index)}
					<ListRow name={rollback.version ?? "An update"} sub={rollback.reason ?? "No reason was recorded"} value={when(rollback.time)} />
				{/each}
			</List>
		</Section>
	{/if}
	<History {updates} />
{/if}
