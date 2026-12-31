<!-- One question before something is done. It stays open while the answer is carried out, says what went wrong if it
     couldn't be, and starts clean each time. The caller keeps what it's about apart from `open`, so the name doesn't go
     while it fades out. What takes longer than an answer from the node (a job, a restart) isn't awaited. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { plainError } from "#lib/state/api.ts"
	import ErrorNote from "./ErrorNote.svelte"

	let {
		open = $bindable(false),
		title,
		action,
		destructive = false,
		onconfirm,
		children,
	}: {
		open?: boolean
		title: string
		/** The button's words: what it does. */
		action: string
		/** It takes something away, or stops something. */
		destructive?: boolean
		onconfirm: () => void | Promise<unknown>
		/** What happens, in a line. */
		children?: Snippet
	} = $props()
	let busy = $state(false)
	let error = $state<string | null>(null)
	$effect.pre(() => {
		if (open) error = null
	})

	async function confirm() {
		busy = true
		error = null
		try {
			await onconfirm()
			open = false
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}
</script>

<AlertDialog.Root bind:open>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>{title}</AlertDialog.Title>
			{#if children}<AlertDialog.Description>{@render children()}</AlertDialog.Description>{/if}
		</AlertDialog.Header>
		<ErrorNote {error} />
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action variant={destructive ? "destructive" : "default"} disabled={busy} onclick={confirm}>{action}</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
