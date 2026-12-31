<!-- People's Two-step sign-in: whom owners require it of. An owner sets up their own first. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import { api } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Required } from "#lib/types.ts"

	let { required, mine, onchanged }: { required: Required; mine: boolean; onchanged: () => Promise<void> } = $props()

	const REQUIRED: Record<Required, string> = { off: "Off", owners: "Owners", everyone: "Everyone" }
	let open = $state(false)
	// What the dialog starts on, each time it opens.
	let choice = $state<string>("everyone")
	function change() {
		choice = required === "off" ? "everyone" : required
		open = true
	}
</script>

<Section title="Two-step sign-in">
	<List>
		{#if mine}
			<ListRow name="Required for" value={REQUIRED[required]} onclick={change} />
		{:else}
			<ListRow name="Required for" sub="Set up your own first" value={REQUIRED[required]} href="/account/two-step/" />
		{/if}
	</List>
</Section>
<FormDialog
	bind:open
	title="Require two-step sign-in"
	description="Anyone who needs it and hasn't set it up does so at their next page."
	submit="Save"
	action={async (form) => {
		await api("/api/v1/two-step", {
			method: "PUT",
			body: { required: field(form, "required"), current_password: field(form, "current_password") },
		})
		open = false
		await onchanged()
	}}
>
	<Choice
		name="required"
		label="Required for"
		bind:value={choice}
		options={[
			{ value: "off", label: "Off", hint: "Each person chooses." },
			{ value: "owners", label: "Owners", hint: "Every owner needs it." },
			{ value: "everyone", label: "Everyone", hint: "Owners and members." },
		]}
	/>
	<CurrentPassword />
</FormDialog>
