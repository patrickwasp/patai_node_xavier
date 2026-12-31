<!-- What the restart's cover says while a rename takes effect. Opened by the old name, this page can't follow the node:
     it offers the new one. -->
<script lang="ts">
	import { buttonVariants } from "#lib/components/ui/button/index.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { byName } from "#lib/system.ts"

	let { name }: { name: string } = $props()
	// The node as this page reached it, before the new name: the page may hear of the new one before it reloads.
	const node = identity().data
	const lost = node ? byName(node, window.location.hostname) : false
</script>

{#if lost}
	<span class="grid justify-items-center gap-3">
		<span>It's {name}.local in about a minute.</span>
		<a href="https://{name}.local/" class={buttonVariants()}>Open {name}.local</a>
	</span>
{:else}
	It comes back as {name}. This page carries on by itself.
{/if}
