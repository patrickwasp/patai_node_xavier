<!-- Account › Two-step sign-in: the authenticator, recovery codes and passkeys. Account has one row, Two-step sign-in,
     opening this page. Removing a passkey asks no password, as an SSH key's doesn't. -->
<script lang="ts">
	import { ask, closed, dismiss, failed, type Confirm } from "#lib/confirm.ts"
	import CircleAlert from "@lucide/svelte/icons/circle-exclamation-point"
	import CircleCheck from "@lucide/svelte/icons/circle-check"
	import KeyRound from "@lucide/svelte/icons/key-round"
	import X from "@lucide/svelte/icons/x"
	import CodeList from "#lib/components/CodeList.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import SavedThem from "#lib/components/SavedThem.svelte"
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { api, FormError, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Passkey, TwoStep } from "#lib/types.ts"
	import { cancelled, makePasskey } from "#lib/webauthn.ts"
	import Group from "./Group.svelte"
	import Line from "./Line.svelte"
	import SetUp from "./SetUp.svelte"

	let { owner }: { owner: boolean } = $props()

	type Open = "setup" | "off" | "codes" | "passkey" | null

	const status = resource<TwoStep>("/_patai/api/two-step")
	let open = $state<Open>(null)
	let codes = $state<{ title: string; codes: string[] } | null>(null)
	let removing = $state<Confirm<Passkey>>(closed)
	const reload = () => status.refresh()
	// A passkey belongs to the name the page was reached at.
	const host = window.location.hostname

	const day = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" })
	const dayOf = (at: string) => day.format(new Date(at))
	const isToday = (at: string) => new Date(at).toDateString() === new Date().toDateString()
	const usedWords = (at: string | null) => (at === null ? "never used" : isToday(at) ? "used today" : `used ${dayOf(at)}`)

	async function remove() {
		const key = removing.about
		if (!key) return
		removing = { ...removing, error: null }
		try {
			await api(`/_patai/api/passkeys/${key.id}`, { method: "DELETE" })
			removing = dismiss(removing)
			await reload()
		} catch (failure) {
			removing = failed(removing, plainError(failure))
		}
	}
</script>

{#if status.error}
	<ErrorNote error={status.error} />
{:else if status.data}
	{@const s = status.data}
	{@const a = s.authenticator}
	{@const names = s.passkey_names}
	<Group title="Authenticator">
		{#if !a}
			<Line title="Off" sub="A code from an app on your phone, after your password.">
				{#snippet action()}<Button size="sm" onclick={() => (open = "setup")}>Set up</Button>{/snippet}
			</Line>
		{:else if a.set_up_again}
			<Line title="A recovery code stood in for a code." sub="Set up your authenticator again.">
				{#snippet icon()}<CircleAlert aria-hidden="true" class="size-5 shrink-0 text-warn-text" />{/snippet}
				{#snippet action()}<Button size="sm" onclick={() => (open = "setup")}>Set up again</Button>{/snippet}
			</Line>
		{:else}
			<Line title="On since {dayOf(a.since)}" sub={s.required ? "Required by owners." : undefined}>
				{#snippet icon()}<CircleCheck aria-hidden="true" class="size-5 shrink-0 text-good-text" />{/snippet}
				{#snippet action()}
					<Button size="sm" variant="outline" disabled={s.required} onclick={() => (open = "off")}>Turn off</Button>
				{/snippet}
			</Line>
		{/if}
	</Group>
	{#if (a || owner) && s.recovery_codes_left !== undefined}
		<Group title="Recovery codes">
			<Line title="{s.recovery_codes_left} of 8 left" sub="Each stands in for your password or a code, once.">
				{#snippet action()}<Button size="sm" variant="outline" onclick={() => (open = "codes")}>New codes</Button>{/snippet}
			</Line>
		</Group>
	{/if}
	<Group title="Passkeys">
		{#each s.passkeys as key (key.id)}
			<Line
				title={key.device || "Passkey"}
				sub="{key.name} · made {dayOf(key.created_at)} · {usedWords(key.used_at)}"
			>
				{#snippet icon()}<KeyRound aria-hidden="true" class="size-5 shrink-0 text-muted-foreground" />{/snippet}
				{#snippet action()}
					<Button
						size="icon-sm"
						variant="ghost"
						aria-label="Remove {key.device || 'passkey'}"
						onclick={() => (removing = ask(key))}
					>
						<X aria-hidden="true" />
					</Button>
				{/snippet}
			</Line>
		{/each}
		{#if s.passkeys.length === 0}
			<Line>
				{#snippet title()}<span class="text-muted-foreground">None yet.</span>{/snippet}
			</Line>
		{/if}
		{#if s.passkeys_here}
			<div class="border-t px-4 py-3">
				<Button size="sm" variant="outline" onclick={() => (open = "passkey")}>Add a passkey</Button>
			</div>
		{:else}
			<p class="border-t px-4 py-3 text-xs text-muted-foreground">
				{#if names.length === 0}
					Passkeys work at the node's tailnet name or its own domain, once it has one.
				{:else}
					Passkeys work at{" "}{#each names as name, i (name)}<span
							>{#if i > 0}{i === names.length - 1 ? " and " : ", "}{/if}<a
								href="https://{name}/account/two-step/"
								class="underline underline-offset-4 hover:text-foreground">{name}</a
							></span
						>{/each}, not at .local.
				{/if}
			</p>
		{/if}
	</Group>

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
	<AlertDialog.Root
		bind:open={
			() => removing.open,
			(o) => {
				if (!o) removing = dismiss(removing)
			}
		}
	>
		<AlertDialog.Content>
			<AlertDialog.Header>
				<AlertDialog.Title>Remove this passkey?</AlertDialog.Title>
				<AlertDialog.Description>{removing.about?.device || "Passkey"}, at {removing.about?.name}.</AlertDialog.Description>
			</AlertDialog.Header>
			<ErrorNote error={removing.error} />
			<AlertDialog.Footer>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
				<AlertDialog.Action variant="destructive" onclick={remove}>Remove</AlertDialog.Action>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	</AlertDialog.Root>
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
