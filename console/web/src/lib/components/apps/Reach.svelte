<!-- Where to reach an app, if it has a way in. -->
<script lang="ts">
	import CopyButton from "#lib/components/CopyButton.svelte"
	import { buttonVariants } from "#lib/components/ui/button/index.ts"
	import { address } from "#lib/apps.ts"
	import type { App } from "#lib/types.ts"

	let { app }: { app: App } = $props()
	const reach = $derived(address(app))
</script>

{#if reach}
	<div class="grid gap-1.5">
		<code class="font-mono text-sm select-all">{reach.url}</code>
		<p class="text-xs text-muted-foreground">{reach.note}</p>
		{#if reach.open}
			<a href={reach.url} target="_blank" rel="noreferrer" class={buttonVariants({ variant: "outline" })}>Open {app.title}</a>
		{:else}
			<CopyButton text={reach.url} label="Copy address" />
		{/if}
	</div>
{/if}
