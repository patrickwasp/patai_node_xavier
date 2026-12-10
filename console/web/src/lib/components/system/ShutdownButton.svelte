<!-- Shutting down, asked first. -->
<script lang="ts">
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"

	let { onconfirm }: { onconfirm: () => void } = $props()
	let asking = $state(false)
</script>

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Trigger>
		{#snippet child({ props })}<Button {...props} variant="outline">Shut down</Button>{/snippet}
	</AlertDialog.Trigger>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Shut the node down?</AlertDialog.Title>
			<AlertDialog.Description>
				Apps stop, and this page says when to unplug it. If nobody does, it starts again after about two minutes.
			</AlertDialog.Description>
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
				Shut down
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
