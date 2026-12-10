<!-- A person's own Account: name, password, their AI use, two-step sign-in, Connect phone, devices and activity. -->
<script lang="ts">
	import KeyRound from "@lucide/svelte/icons/key-round"
	import LogOut from "@lucide/svelte/icons/log-out"
	import QrCode from "@lucide/svelte/icons/qr-code"
	import UserRound from "@lucide/svelte/icons/user-round"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import TwoStepRow from "#lib/components/twostep/TwoStepRow.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import OwnUsage from "#lib/components/usage/OwnUsage.svelte"
	import { roleLabel } from "#lib/labels.ts"
	import { api, FormError, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { session } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Code, Device, Me } from "#lib/types.ts"
	import Activity from "./Activity.svelte"
	import CodeQR from "./CodeQR.svelte"
	import DeviceTable from "./DeviceTable.svelte"

	const SIGNED_OUT = "/_patai/sign-in/?next=%2F"

	const me = resource<Me>("/_patai/api/me")
	const list = resource<{ devices: Device[]; this: number }>("/_patai/api/devices")
	let renaming = $state(false)
	let changing = $state(false)
	let code = $state<Code | null>(null)
	let codeError = $state<string | null>(null)
	let everywhere = $state(false)
	let signOutError = $state<string | null>(null)

	async function signOut(device: Device) {
		signOutError = null
		try {
			await api(`/_patai/api/devices/${device.id}`, { method: "DELETE" })
			if (device.id === list.data?.this) window.location.assign(SIGNED_OUT)
			else await list.refresh()
		} catch (failure) {
			signOutError = plainError(failure)
		}
	}

	async function showCode() {
		codeError = null
		try {
			code = await api<Code>("/_patai/api/connect", { method: "POST" })
		} catch (failure) {
			codeError = plainError(failure)
		}
	}

	async function rename(form: FormData) {
		await api("/_patai/api/me", { method: "PUT", body: { name: field(form, "name") } })
		renaming = false
		await me.refresh()
		await session().refresh()
	}

	async function changePassword(form: FormData) {
		if (field(form, "password") !== field(form, "again")) throw new FormError("The two don't match.")
		await api("/_patai/api/password", {
			method: "POST",
			body: { current: field(form, "current"), password: field(form, "password") },
		})
		changing = false
		await list.refresh()
	}

	async function signOutEverywhere() {
		await api("/_patai/api/devices", { method: "DELETE" })
		window.location.assign(SIGNED_OUT)
	}
</script>

{#if me.error}
	<ErrorNote error={me.error} />
{:else if me.data}
	{@const person = me.data.person}
	<Panel title="You">
		<dl class="grid gap-2 text-sm sm:grid-cols-[10rem_1fr]">
			<dt class="text-muted-foreground">Name</dt>
			<dd>{person.name}</dd>
			<dt class="text-muted-foreground">Username</dt>
			<dd class="font-mono">{person.username}</dd>
			<dt class="text-muted-foreground">Role</dt>
			<dd>{roleLabel(person.role)}</dd>
		</dl>
		<div class="flex flex-wrap gap-2">
			<Button size="sm" variant="outline" onclick={() => (renaming = true)}>
				<UserRound aria-hidden="true" />
				Change name
			</Button>
			<Button size="sm" variant="outline" onclick={() => (changing = true)}>
				<KeyRound aria-hidden="true" />
				Change password
			</Button>
		</div>
	</Panel>

	<OwnUsage />

	<TwoStepRow />

	<Panel title="Connect phone">
		{#snippet action()}
			<Button size="sm" variant="outline" onclick={showCode}>
				<QrCode aria-hidden="true" />
				Show code
			</Button>
		{/snippet}
		<ErrorNote error={codeError} />
		{#if code}
			<CodeQR {code} label="Connect phone code" />
		{:else}
			<Muted>Anyone who scans the code signs in as you.</Muted>
		{/if}
	</Panel>

	<Panel title="Devices">
		{#snippet action()}
			<Button size="sm" variant="outline" onclick={() => (everywhere = true)}>
				<LogOut aria-hidden="true" />
				Sign out everywhere
			</Button>
		{/snippet}
		<Muted>Owners can see your devices, sign-ins and the addresses they came from.</Muted>
		<ErrorNote error={signOutError ?? list.error} />
		{#if list.data}
			<DeviceTable id="my-devices" devices={list.data.devices} current={list.data.this} onsignout={signOut} />
		{/if}
	</Panel>

	<Activity />

	<FormDialog bind:open={renaming} title="Change name" submit="Save" action={rename}>
		<Field label="Name" name="name" value={person.name} maxlength={100} required />
	</FormDialog>

	<FormDialog
		bind:open={changing}
		title="Change password"
		description="Your other devices are signed out."
		submit="Change"
		action={changePassword}
	>
		<Field label="Current password" name="current" type="password" autocomplete="current-password" required />
		<Field
			label="New password"
			name="password"
			type="password"
			autocomplete="new-password"
			hint="At least 10 characters."
			minlength={10}
			required
		/>
		<Field label="New password again" name="again" type="password" autocomplete="new-password" required />
	</FormDialog>

	<FormDialog
		bind:open={everywhere}
		title="Sign out everywhere?"
		description="Every device, this one too."
		submit="Sign out"
		destructive
		action={signOutEverywhere}
	/>
{/if}
