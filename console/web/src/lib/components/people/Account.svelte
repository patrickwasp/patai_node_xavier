<!-- A person's own Account: who they are, how they sign in, their AI use, devices and activity. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import TwoStepRow from "#lib/components/twostep/TwoStepRow.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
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
	<Section title="You">
		<List>
			<ListRow name="Name" value={person.name} onclick={() => (renaming = true)} />
			<Fact label="Username" value={person.username} />
			<Fact label="Role" value={roleLabel(person.role)} />
		</List>
	</Section>

	<Section title="Sign-in">
		<ErrorNote error={codeError} />
		<List>
			<ListRow name="Password" onclick={() => (changing = true)} />
			<TwoStepRow />
			<ListRow name="Connect phone" sub="A code its patai app scans" onclick={() => void showCode()} />
		</List>
	</Section>

	<OwnUsage />

	<Section title="Devices" note="Owners can see your devices, sign-ins and the addresses they came from.">
		{#snippet action()}
			<Button size="sm" variant="outline" onclick={() => (everywhere = true)}>Sign out everywhere</Button>
		{/snippet}
		<ErrorNote error={signOutError ?? list.error} />
		{#if list.data}
			<DeviceTable id="my-devices" devices={list.data.devices} current={list.data.this} onsignout={signOut} />
		{/if}
	</Section>

	<Activity />

	<Dialog.Root bind:open={() => code !== null, (open) => !open && (code = null)}>
		<Dialog.Content>
			<Dialog.Header>
				<Dialog.Title>Connect phone</Dialog.Title>
				<Dialog.Description>Anyone who scans the code signs in as you.</Dialog.Description>
			</Dialog.Header>
			{#if code}<CodeQR {code} label="Connect phone code" />{/if}
		</Dialog.Content>
	</Dialog.Root>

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
