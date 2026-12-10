<!-- Turn on, giving the owner's account first: the app makes it at its first start, and the node keeps it only until
     then. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { api, FormError } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { App, WorkloadStack } from "#lib/types.ts"

	let {
		app,
		stack,
		disabled,
		ondone,
	}: { app: App; stack: WorkloadStack; disabled: boolean; ondone: () => Promise<void> } = $props()

	let open = $state(false)
	const once = $derived(stack.secrets.filter((secret) => secret.once))
	const email = $derived(once.find((secret) => secret.name.endsWith("email")))
	const username = $derived(once.find((secret) => secret.name.endsWith("username")))
	const password = $derived(once.find((secret) => secret.name.endsWith("password")))

	async function turnOn(form: FormData) {
		const given = field(form, "password")
		if (given !== field(form, "again")) throw new FormError("The passwords don't match.")
		for (const [secret, value] of [
			[email, email && field(form, "email").trim()],
			[username, username && field(form, "username").trim()],
			[password, given],
		] as const) {
			if (!secret || !value) continue
			await api(`/api/v1/workloads/${encodeURIComponent(stack.name)}/secrets/${encodeURIComponent(secret.name)}`, {
				method: "PUT",
				body: { value },
			})
		}
		open = false
		await ondone()
	}
</script>

<Button {disabled} onclick={() => (open = true)}>Turn on</Button>
<FormDialog
	bind:open
	title="Your {app.title} account"
	description="The owner's account. You add everyone else in the app."
	submit="Turn on"
	action={turnOn}
>
	{#if email}<Field label="Email" name="email" type="email" autocomplete="off" required />{/if}
	{#if username}
		<Field
			label="Username"
			name="username"
			autocomplete="off"
			pattern="[A-Za-z0-9_.]+"
			hint="Letters, digits, underscores and dots."
			required
		/>
	{/if}
	<Field label="Password" name="password" type="password" autocomplete="new-password" minlength={8} required />
	<Field label="Password again" name="again" type="password" autocomplete="new-password" required />
</FormDialog>
