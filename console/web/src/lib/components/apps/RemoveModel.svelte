<!-- Remove a model, once asked. -->
<script lang="ts">
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"

	let { name, disabled, onconfirm }: { name: string; disabled: boolean; onconfirm: () => void } = $props()
	let asking = $state(false)
</script>

<AlertDialog.Root bind:open={asking}>
	<AlertDialog.Trigger>
		{#snippet child({ props })}<Button {...props} size="sm" variant="ghost" {disabled}>Remove</Button>{/snippet}
	</AlertDialog.Trigger>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Remove {name}?</AlertDialog.Title>
			<AlertDialog.Description>It's removed from this node.</AlertDialog.Description>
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
				Remove
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
