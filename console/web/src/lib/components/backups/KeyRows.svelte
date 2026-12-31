<!-- The backup key's rows: which it is, with a new one (shown once, kept once given back), and a check of one given back. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import type { Backups, MadeKey } from "#lib/backups.ts"
	import { when } from "#lib/format.ts"
	import { api, FormError } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import KeyInput from "./KeyInput.svelte"
	import KeyShown from "./KeyShown.svelte"

	let { backups, onchange }: { backups: Backups; onchange: (next: Backups) => void } = $props()
	let asking = $state(false)
	let made = $state<MadeKey | null>(null)
	let checking = $state(false)
	// The key a key given back matched, so a key replaced since says nothing.
	let matched = $state<string | null>(null)
	const key = $derived(backups.key)
</script>

<ListRow
	name="Backup key"
	sub={key ? `${key.id} · Added ${when(key.made)}` : "None"}
	onclick={() => (asking = true)}
/>
{#if key}
	<ListRow
		name="Check your key"
		onclick={() => {
			matched = null
			checking = true
		}}
	>
		{#snippet sub()}
			{#if matched === key.id}<span role="status">That's the one</span>{:else}Without it, a backup can't be opened{/if}
		{/snippet}
	</ListRow>
{/if}
<FormDialog
	bind:open={asking}
	title={key ? "Replace the backup key?" : "Add a backup key"}
	description={key ? "Backups made before stay with the old key." : "Backups are encrypted with it. Only you keep it."}
	submit={key ? "Replace key" : "Add a key"}
	action={async (form) => {
		const result = await api<MadeKey>("/api/v1/backups/key", {
			method: "POST",
			body: { current_password: field(form, "current_password") },
		})
		asking = false
		made = result
	}}
>
	<CurrentPassword />
</FormDialog>
{#if made}
	<KeyShown
		{made}
		ondone={(next) => {
			made = null
			onchange(next)
		}}
		oncancel={() => (made = null)}
	/>
{/if}
<FormDialog
	bind:open={checking}
	title="Check a key"
	submit="Check"
	action={async (form) => {
		const result = await api<{ id: string; matches: boolean }>("/api/v1/backups/key/check", {
			method: "POST",
			body: { secret: field(form, "secret") },
		})
		if (!result.matches) throw new FormError(`That's key ${result.id}, not this node's.`)
		checking = false
		matched = result.id
	}}
>
	<KeyInput />
</FormDialog>
