<!-- A dialog that is one form. A failure stays in the dialog, and closing it forgets everything typed. -->
<script lang="ts">
	import type { Snippet } from "svelte"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import FormDialogBody from "./FormDialogBody.svelte"

	let {
		open = $bindable(false),
		title,
		description,
		submit,
		destructive = false,
		action,
		children,
		class: className = "",
	}: {
		open?: boolean
		title: string
		description?: string | Snippet
		submit: string
		destructive?: boolean
		action: (form: FormData) => Promise<void>
		children?: Snippet
		class?: string
	} = $props()
</script>

<Dialog.Root bind:open>
	<Dialog.Content class={className}>
		<FormDialogBody {title} {description} {submit} {destructive} {action} {children} />
	</Dialog.Content>
</Dialog.Root>
