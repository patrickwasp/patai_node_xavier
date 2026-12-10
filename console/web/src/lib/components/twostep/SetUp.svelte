<!-- Setting up the authenticator from Account: the password, then a new key, turned on with its first code. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { api } from "#lib/state/api.ts"
	import { field, Submit } from "#lib/state/work.svelte.ts"
	import { loadQr, type Started } from "#lib/twostep.ts"
	import AuthenticatorSteps from "./AuthenticatorSteps.svelte"

	let {
		onclose,
		oncodes,
	}: { onclose: () => void; oncodes: (codes: string[] | null) => void | Promise<void> } = $props()
	let started = $state<Started | null>(null)

	const submit = new Submit(async (form) => {
		if (!started) {
			const begun = await api<Started>("/_patai/api/two-step/authenticator", {
				method: "POST",
				body: { current_password: field(form, "current_password") },
			})
			// The QR is drawn with the steps.
			await loadQr().catch(() => {})
			started = begun
			return
		}
		const out = await api<{ recovery_codes?: string[] }>("/_patai/api/two-step/authenticator/confirm", {
			method: "POST",
			body: { code: field(form, "code") },
		})
		void oncodes(out.recovery_codes ?? null)
	})
</script>

<Dialog.Root
	open={true}
	onOpenChange={(open) => {
		if (!open) onclose()
	}}
>
	<Dialog.Content>
		{#key started !== null}
			<form onsubmit={submit.onsubmit} class="grid gap-4">
				<Dialog.Header>
					<Dialog.Title>Set up your authenticator</Dialog.Title>
				</Dialog.Header>
				{#if started}<AuthenticatorSteps {started} />{:else}<CurrentPassword />{/if}
				<ErrorNote error={submit.error} />
				<Dialog.Footer>
					<Dialog.Close>
						{#snippet child({ props })}<Button {...props} type="button" variant="outline">Cancel</Button>{/snippet}
					</Dialog.Close>
					<Button type="submit" disabled={submit.busy}>
						{submit.busy ? "Working…" : started ? "Turn on" : "Continue"}
					</Button>
				</Dialog.Footer>
			</form>
		{/key}
	</Dialog.Content>
</Dialog.Root>
