<!-- A new name for the node, which restarts it to take it. -->
<script lang="ts">
	import { untrack } from "svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { startJob } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Job } from "#lib/types.ts"

	let { open = $bindable(false), onrenamed }: { open?: boolean; onrenamed: (name: string, job: Job) => void } = $props()
	let typed = $state("")
	const node = $derived(identity().data)
	$effect.pre(() => {
		// Only as it opens: the name coming again mustn't undo what's typed.
		if (open) typed = untrack(() => identity().data?.name ?? "")
	})
</script>

<FormDialog
	bind:open
	title="Rename {node?.name ?? 'this node'}?"
	description="It restarts, which takes about two minutes, and everyone signs in again."
	submit="Rename and restart"
	action={async (form) => {
		const name = field(form, "name").trim().toLowerCase()
		const job = await startJob("/api/v1/rename", { name })
		open = false
		onrenamed(name, job)
	}}
>
	<Field
		label="New name"
		name="name"
		bind:value={typed}
		autocomplete="off"
		autocapitalize="none"
		spellcheck={false}
		class="font-mono"
		pattern="[A-Za-z0-9\-]+"
		title="Letters, digits and hyphens"
		hint="Its address: {typed.trim().toLowerCase() || 'name'}.local"
		required
	/>
</FormDialog>
