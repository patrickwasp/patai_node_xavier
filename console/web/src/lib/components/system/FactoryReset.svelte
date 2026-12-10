<!-- For a change of owner: everything goes, the node gets a new identity, and the next owner claims it. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { api } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"

	const DISK_ON_RESET = [
		{ value: "erase", label: "Erase it", hint: "Models, images and outputs are gone for good." },
		{ value: "keep", label: "Leave it for the next owner", hint: "Nothing on it runs until they choose to keep or erase it." },
	]

	let { onstarted }: { onstarted: (code: string) => void } = $props()
	let asking = $state(false)
	const node = $derived(identity().data)
</script>

<Panel title="Factory reset">
	<Muted>
		For a change of owner. Removes every person, token, SSH key and setting, gives the node a new identity and restarts
		it. This can't be undone.
	</Muted>
	<Button variant="outline" onclick={() => (asking = true)}>Reset this node</Button>
	<FormDialog
		bind:open={asking}
		title="Reset this node?"
		description="Everyone loses access at once, including you, and the node will need claiming again."
		submit="Reset this node"
		destructive
		action={async (form) => {
			const result = await api<{ claim_code: string }>("/api/v1/factory-reset", {
				method: "POST",
				body: {
					name: field(form, "name"),
					keep_data: field(form, "disk") === "keep",
					current_password: field(form, "current_password"),
				},
			})
			asking = false
			onstarted(result.claim_code)
		}}
	>
		<Choice name="disk" label="What happens to the NVMe" options={DISK_ON_RESET} value="erase" />
		<Field
			label="Type this node's name: {node?.name ?? ''}"
			name="name"
			autocomplete="off"
			autocapitalize="none"
			spellcheck={false}
			class="font-mono"
			required
		/>
		<CurrentPassword />
	</FormDialog>
</Panel>
