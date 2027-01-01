<!-- What the restart's cover says while a rename takes effect. Opened by the old name, this page can't follow the node:
     it offers the new one once it's likely up (this page can't ask: the browser doesn't trust the new name yet), with the
     fingerprint to know it by. -->
<script lang="ts">
	import { onMount } from "svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import Fingerprint from "#lib/components/system/Fingerprint.svelte"
	import { identity } from "#lib/state/node.svelte.ts"
	import { byName } from "#lib/system.ts"

	// When the node's pages answer again: 80 s on the Xavier.
	const ABOUT_A_RESTART_MS = 90_000

	let { name }: { name: string } = $props()
	// The node as this page reached it, before the new name: the page may hear of the new one before it reloads.
	const node = identity().data
	const lost = node ? byName(node, window.location.hostname) : false
	let up = $state(false)
	onMount(() => {
		const timer = setTimeout(() => (up = true), ABOUT_A_RESTART_MS)
		return () => clearTimeout(timer)
	})
</script>

{#if lost}
	<span class="grid justify-items-center gap-3">
		<span>It's {name}.local in about two minutes.</span>
		{#if up}<Button href="https://{name}.local/">Open {name}.local</Button>{:else}<Button disabled>Open {name}.local</Button>{/if}
		{#if node?.fingerprint}
			<span>Your browser may warn about the name. It's the node if the fingerprint is</span>
			<Fingerprint value={node.fingerprint} />
		{/if}
	</span>
{:else}
	It comes back as {name}. This page carries on by itself.
{/if}
