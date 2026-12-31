<!-- About: what this node is, and what proves it's this one. -->
<script lang="ts">
	import CopyButton from "#lib/components/CopyButton.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { identity } from "#lib/state/node.svelte.ts"

	const node = $derived(identity().data)
</script>

<PageHead title="About" />
{#if node}
	<List>
		<Fact label="Name" value={node.name} />
		<Fact label="Address" value="{node.name}.local" />
		<ListRow name="Release" value={node.release} href="/updates/" />
	</List>
	{#if node.fingerprint}
		<Section title="Certificate fingerprint" note="The node's screen shows the same one.">
			<List>
				<ListRow>
					{#snippet name()}
						<!-- It wraps between its pairs. -->
						<code class="font-mono text-sm">{#each node.fingerprint?.split(":") ?? [] as pair, i (i)}{#if i > 0}:<wbr />{/if}{pair}{/each}</code>
					{/snippet}
					{#snippet end()}<CopyButton text={node.fingerprint ?? ""} label="Copy the fingerprint" compact />{/snippet}
				</ListRow>
			</List>
		</Section>
	{/if}
{/if}
