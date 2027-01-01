<!-- Following a restart: over the whole page while the node is away, which carries on by itself once it's back, or why it
     couldn't restart. Gone with its page. -->
<script lang="ts">
	import { onDestroy, type Snippet } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import type { Restart } from "./restart.svelte.ts"

	let { restart, children }: { restart: Restart; children?: Snippet } = $props()
	onDestroy(() => restart.dispose())
</script>

{#if restart.restarting}
	<div role="status" class="fixed inset-0 z-50 grid place-items-center bg-background p-6">
		<div class="grid max-w-sm justify-items-center gap-3 text-center">
			<Spinner class="size-8" />
			<p class="text-lg font-semibold">The node is restarting</p>
			<Muted>{#if children}{@render children()}{:else}About two minutes. This page carries on by itself.{/if}</Muted>
			{#if restart.slow}
				<Notice level="warn" title="This is taking longer than it should" class="text-left">
					Check its power and network cable. If its address changed, its screen shows the new one.
				</Notice>
			{/if}
		</div>
	</div>
{:else}
	<ErrorNote error={restart.error} />
{/if}
