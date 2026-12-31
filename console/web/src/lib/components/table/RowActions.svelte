<!-- A row's actions, in a menu behind ⋯. children are DropdownMenu.Item's. -->
<script lang="ts">
	import Ellipsis from "@lucide/svelte/icons/ellipsis"
	import type { Snippet } from "svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"

	let { label, children }: { label: string; children: Snippet } = $props()
</script>

<div class="flex justify-end">
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button {...props} size="icon-sm" variant="ghost" class="size-11 md:size-9" aria-label={label}><Ellipsis aria-hidden="true" /></Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-auto min-w-40">{@render children()}</DropdownMenu.Content>
	</DropdownMenu.Root>
</div>
