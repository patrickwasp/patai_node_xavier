<!-- The support bundle: it's what the owner hands to someone else, so it takes the password each time. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import { download } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"

	let open = $state(false)
	let done = $state(false)
</script>

<List>
	<ListRow
		name="Support bundle"
		onclick={() => {
			done = false
			open = true
		}}
	>
		{#snippet sub()}<span role="status">{done ? "Downloaded" : "Logs and settings as a ZIP, for whoever is helping you"}</span>{/snippet}
	</ListRow>
</List>
<FormDialog
	bind:open
	title="Download the support bundle?"
	description="It holds the node's logs and the addresses of devices on its network. Keys, passwords and what apps printed stay out."
	submit="Download"
	action={async (form) => {
		const now = new Date()
		const stamp = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`
		await download("/api/v1/support-bundle", `${identity().data?.name}-support-${stamp}.zip`, {
			current_password: field(form, "current_password"),
		})
		open = false
		done = true
	}}
>
	<CurrentPassword />
</FormDialog>
