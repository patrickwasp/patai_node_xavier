<!-- The backup key: which it is, a new one (shown once, kept once given back), and a check of one given back. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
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

{#snippet checkKey()}
	<Button
		size="sm"
		variant="ghost"
		onclick={() => {
			matched = null
			checking = true
		}}
	>
		Check a key
	</Button>
{/snippet}

<Panel id="key" title="Backup key" action={key ? checkKey : undefined}>
	{#if key}
		<dl class="grid gap-1.5">
			<Row label="Key"><code class="font-mono">{key.id}</code></Row>
			<Row label="Added">{when(key.made)}</Row>
		</dl>
	{:else}
		<Muted>Backups are encrypted with a key you keep. The node keeps only what encrypts, never what opens.</Muted>
	{/if}
	{#if key && matched === key.id}<Notice level="good">That's this node's key.</Notice>{/if}
	<Button variant="outline" onclick={() => (asking = true)}>{key ? "Replace key" : "Add a key"}</Button>
	<FormDialog
		bind:open={asking}
		title={key ? "Replace the backup key?" : "Add a backup key"}
		description={key ? "Backups made before stay with the old key." : undefined}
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
</Panel>
