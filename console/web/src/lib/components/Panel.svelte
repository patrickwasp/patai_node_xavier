<!-- A card with a title. Most of the console is these. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import * as Card from "#lib/components/ui/card/index.ts"
	import { cn } from "#lib/utils.ts"

	let {
		title,
		action,
		children,
		class: className = "",
		id,
	}: { title: string | Snippet; action?: Snippet; children: Snippet; class?: string; id?: string } = $props()
</script>

<Card.Root {id} class={cn("scroll-mt-20", className)}>
	<Card.Header class="flex items-center justify-between gap-3">
		<Card.Title>
			<h2>{#if typeof title === "string"}{title}{:else}{@render title()}{/if}</h2>
		</Card.Title>
		{@render action?.()}
	</Card.Header>
	<Card.Content class="grid gap-3">{@render children()}</Card.Content>
</Card.Root>
