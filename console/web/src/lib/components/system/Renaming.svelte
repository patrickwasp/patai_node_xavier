<!-- What the restart overlay says while a rename takes effect. -->
<script lang="ts">
	import { identity } from "#lib/state/node.svelte.ts"
	import { byName } from "#lib/system.ts"

	let { name }: { name: string } = $props()
	// The node as this page reached it, before the new name: the page may hear of the new one before it reloads.
	const node = identity().data
	const url = $derived(`https://${name}.local/`)
</script>

{#if node && byName(node, window.location.hostname)}This page uses the old name, so it can't follow the node. In about a
	minute, open{" "}<a href={url} class="font-mono underline underline-offset-4">{url}</a>{" "}and sign in there.{:else}It
	comes back as {name}. This page will move on by itself, and you'll sign in again.{/if}{" "}{#if node?.fingerprint}The
	certificate stays the same, so your browser may warn about the name: it's the node if the fingerprint is
	<code class="font-mono text-xs break-all">{node.fingerprint}</code>.{/if}
