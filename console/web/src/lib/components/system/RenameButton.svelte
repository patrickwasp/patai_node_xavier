<!-- A new name for the node, which restarts it to take it. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { startJob } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Job } from "#lib/types.ts"

	let { onrenamed }: { onrenamed: (name: string, job: Job) => void } = $props()
	let asking = $state(false)
	const node = $derived(identity().data)
</script>

<Button variant="outline" size="sm" onclick={() => (asking = true)}>Rename</Button>
<FormDialog
	bind:open={asking}
	title="Rename this node?"
	description="The node restarts to take the new name, which stops any app for about a minute, and everyone signs in again."
	submit="Rename and restart"
	action={async (form) => {
		const name = field(form, "name").trim().toLowerCase()
		const job = await startJob("/api/v1/rename", { name })
		asking = false
		onrenamed(name, job)
	}}
>
	<Field
		label="New name"
		name="name"
		value={node?.name ?? ""}
		autocomplete="off"
		autocapitalize="none"
		spellcheck={false}
		class="font-mono"
		hint="Lower-case letters, digits and hyphens. It's also the node's address on this network, name.local."
		required
	/>
</FormDialog>
