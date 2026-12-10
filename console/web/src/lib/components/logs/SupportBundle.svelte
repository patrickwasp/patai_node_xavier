<!-- The support bundle: it's what the owner hands to someone else, so it takes the password each time. -->
<script lang="ts">
	import Download from "@lucide/svelte/icons/download"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { download } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"

	let open = $state(false)
	let done = $state(false)
</script>

<Panel title="Support bundle">
	<Muted>Logs and settings as a ZIP, for whoever is helping you. Keys, passwords and what apps printed stay out.</Muted>
	{#if done}<Notice level="good">Downloaded.</Notice>{/if}
	<div>
		<Button
			variant="outline"
			onclick={() => {
				done = false
				open = true
			}}
		>
			<Download aria-hidden="true" />
			Download
		</Button>
	</div>
	<FormDialog
		bind:open
		title="Download the support bundle?"
		description="It holds the node's logs and the addresses of devices on its network."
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
</Panel>
