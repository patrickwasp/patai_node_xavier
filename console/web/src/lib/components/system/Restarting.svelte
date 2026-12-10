<!-- Over the whole page while the node restarts: this page carries on by itself once it's back. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Spinner from "#lib/components/Spinner.svelte"

	let { slow, children }: { slow: boolean; children: Snippet } = $props()
</script>

<div role="status" class="fixed inset-0 z-50 grid place-items-center bg-background p-6">
	<div class="grid max-w-sm justify-items-center gap-3 text-center">
		<Spinner class="size-8" />
		<p class="text-lg font-semibold">The node is restarting</p>
		<Muted>{@render children()}</Muted>
		{#if slow}
			<Notice level="warn" title="This is taking longer than it should" class="text-left">
				Check that the node has power and is on the network. If it came back with a new address, its screen shows it.
			</Notice>
		{/if}
	</div>
</div>
