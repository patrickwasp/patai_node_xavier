<!-- Account › Two-step sign-in: the authenticator, recovery codes and passkeys. Account has one row, Two-step sign-in,
     opening this page. Removing a passkey asks no password, as an SSH key's doesn't. -->
<script lang="ts">
	import CodeList from "#lib/components/CodeList.svelte"
	import Confirm from "#lib/components/Confirm.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import StateText from "#lib/components/list/StateText.svelte"
	import SavedThem from "#lib/components/SavedThem.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { api, FormError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Passkey, TwoStep } from "#lib/types.ts"
	import { cancelled, makePasskey } from "#lib/webauthn.ts"
	import SetUp from "./SetUp.svelte"

	let { owner }: { owner: boolean } = $props()

	type Open = "setup" | "off" | "codes" | "passkey" | null

	const status = resource<TwoStep>("/_patai/api/two-step")
	let open = $state<Open>(null)
	let codes = $state<{ title: string; codes: string[] } | null>(null)
	let removing = $state<Passkey | null>(null)
	let asking = $state(false)
	const reload = () => status.refresh()
	// A passkey belongs to the name the page was reached at.
	const host = window.location.hostname

	const day = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" })
	const dayOf = (at: string) => day.format(new Date(at))
	const isToday = (at: string) => new Date(at).toDateString() === new Date().toDateString()
	const usedWords = (at: string | null) => (at === null ? "Never used" : isToday(at) ? "Used today" : `Used ${dayOf(at)}`)

	async function remove() {
		if (!removing) return
		await api(`/_patai/api/passkeys/${removing.id}`, { method: "DELETE" })
		await reload()
	}
</script>

{#if status.error}
	<ErrorNote error={status.error} />
{:else if status.data}
	{@const s = status.data}
	{@const a = s.authenticator}
	{@const names = s.passkey_names}
	<Section title="Authenticator">
		<List>
			{#if !a}
				<ListRow name="Off" sub="A code from an app on your phone, after your password">
					{#snippet end()}<Button size="sm" onclick={() => (open = "setup")}>Set up</Button>{/snippet}
				</ListRow>
			{:else if a.set_up_again}
				<ListRow name="Set it up again">
					{#snippet sub()}<StateText level="warn" text="You signed in with a recovery code instead" />{/snippet}
					{#snippet end()}<Button size="sm" onclick={() => (open = "setup")}>Set up again</Button>{/snippet}
				</ListRow>
			{:else}
				<ListRow name="On" sub="Since {dayOf(a.since)}{s.required ? ' · Required by owners' : ''}">
					{#snippet end()}
						<Button size="sm" variant="outline" disabled={s.required} onclick={() => (open = "off")}>Turn off</Button>
					{/snippet}
				</ListRow>
			{/if}
			{#if (a || owner) && s.recovery_codes_left !== undefined}
				<ListRow name="Recovery codes" sub="{s.recovery_codes_left} of 8 left · Each stands in for your password or a code, once">
					{#snippet end()}<Button size="sm" variant="outline" onclick={() => (open = "codes")}>New codes</Button>{/snippet}
				</ListRow>
			{/if}
		</List>
	</Section>
	{#snippet addPasskey()}<Button size="sm" variant="outline" onclick={() => (open = "passkey")}>Add a passkey</Button>{/snippet}
	{#snippet where()}
		{#if names.length === 0}
			Passkeys work at the node's Tailscale name or your own name for it.
		{:else}
			Passkeys work at{" "}{#each names as name, i (name)}<span
					>{#if i > 0}{i === names.length - 1 ? " and " : ", "}{/if}<a
						href="https://{name}/account/two-step/"
						class="underline underline-offset-4 hover:text-foreground">{name}</a
					></span
				>{/each}, not at .local.
		{/if}
	{/snippet}
	<Section title="Passkeys" action={s.passkeys_here ? addPasskey : undefined} note={s.passkeys_here ? undefined : where}>
		{#if s.passkeys.length === 0}
			<Empty title="No passkeys yet" />
		{:else}
			<List>
				{#each s.passkeys as key (key.id)}
					<ListRow name={key.device || "Passkey"} sub="{key.name} · Made {dayOf(key.created_at)} · {usedWords(key.used_at)}">
						{#snippet end()}
							<Button
								size="sm"
								variant="outline"
								aria-label="Remove {key.device || 'passkey'}"
								onclick={() => {
									removing = key
									asking = true
								}}>Remove</Button
							>
						{/snippet}
					</ListRow>
				{/each}
			</List>
		{/if}
	</Section>

	{#if open === "setup"}
		<SetUp
			onclose={() => (open = null)}
			oncodes={async (given) => {
				open = null
				if (given) codes = { title: "Save your recovery codes", codes: given }
				await reload()
			}}
		/>
	{/if}
	<FormDialog
		bind:open={() => open === "off", (o) => (open = o ? "off" : null)}
		title="Turn off two-step sign-in?"
		description="Your password alone will sign you in."
		submit="Turn off"
		destructive
		action={async (form) => {
			await api("/_patai/api/two-step/authenticator", {
				method: "DELETE",
				body: { current_password: field(form, "current_password") },
			})
			open = null
			await reload()
		}}
	>
		<CurrentPassword />
	</FormDialog>
	<FormDialog
		bind:open={() => open === "codes", (o) => (open = o ? "codes" : null)}
		title="New recovery codes?"
		description="Your old codes stop working."
		submit="Continue"
		action={async (form) => {
			const out = await api<{ recovery_codes: string[] }>("/_patai/api/two-step/recovery-codes", {
				method: "POST",
				body: { current_password: field(form, "current_password") },
			})
			open = null
			codes = { title: "Your new recovery codes", codes: out.recovery_codes }
			await reload()
		}}
	>
		<CurrentPassword />
	</FormDialog>
	<FormDialog
		bind:open={() => open === "passkey", (o) => (open = o ? "passkey" : null)}
		title="Add a passkey"
		description="For {host}. Your browser asks for Face ID, a fingerprint or a PIN next."
		submit="Continue"
		action={async (form) => {
			const begun = await api<{ ticket: string; options: { publicKey: unknown } }>("/_patai/api/passkeys/options", {
				method: "POST",
				body: { current_password: field(form, "current_password") },
			})
			let credential: unknown
			try {
				credential = await makePasskey(begun.options)
			} catch (failure) {
				throw new FormError(cancelled(failure) ? "Not added." : "This browser couldn't make a passkey.")
			}
			await api("/_patai/api/passkeys", { method: "POST", body: { ticket: begun.ticket, credential } })
			open = null
			await reload()
		}}
	>
		<CurrentPassword />
	</FormDialog>
	<Confirm bind:open={asking} title="Remove this passkey?" action="Remove" destructive onconfirm={remove}>
		{removing?.device || "Passkey"}, at {removing?.name}.
	</Confirm>
	{#if codes}
		{@const shown = codes}
		<Dialog.Root open={true}>
			<Dialog.Content showCloseButton={false} interactOutsideBehavior="ignore" escapeKeydownBehavior="ignore">
				<div class="grid gap-4">
					<Dialog.Header>
						<Dialog.Title>{shown.title}</Dialog.Title>
						<Dialog.Description>Shown once. Each one stands in for your password or a code, once.</Dialog.Description>
					</Dialog.Header>
					<CodeList codes={shown.codes} />
					<SavedThem
						ondone={() => {
							codes = null
						}}
						label="Done"
					/>
				</div>
			</Dialog.Content>
		</Dialog.Root>
	{/if}
{/if}
