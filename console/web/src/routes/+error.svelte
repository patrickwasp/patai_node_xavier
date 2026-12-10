<script lang="ts">
	import { page } from "$app/state"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title(page.status === 404 ? "Not found" : "Not possible")}</title></svelte:head>
<main class="mx-auto grid min-h-svh max-w-sm content-center gap-3 px-4">
	{#if page.status === 404}
		<ErrorNote error="There's no such page." />
		<Button href="/" variant="outline">Your apps</Button>
	{:else}
		<ErrorNote error="This page couldn't be shown." />
		<Button variant="outline" onclick={() => location.reload()}>Try again</Button>
	{/if}
</main>
