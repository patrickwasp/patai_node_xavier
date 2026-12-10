<!-- A restart, asked first. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"

	let {
		label,
		title,
		variant = "outline",
		onconfirm,
		children,
	}: { label: string; title: string; variant?: "outline" | "default"; onconfirm: () => void; children: Snippet } = $props()
	let asking = $state(false)
</script>

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Trigger>
		{#snippet child({ props })}<Button {...props} {variant}>{label}</Button>{/snippet}
	</AlertDialog.Trigger>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{title}</AlertDialog.Title>
			<AlertDialog.Description>{@render children()}</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				variant="destructive"
				onclick={() => {
					asking = false
					onconfirm()
				}}
			>
				Restart
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
