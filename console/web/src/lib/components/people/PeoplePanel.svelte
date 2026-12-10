<!-- The People page: an owner's. Who requires two-step sign-in, then everyone, each with what an owner can do to them. -->
<script lang="ts">
	import Boxes from "@lucide/svelte/icons/boxes"
	import KeyRound from "@lucide/svelte/icons/key-round"
	import MonitorSmartphone from "@lucide/svelte/icons/monitor-smartphone"
	import Plus from "@lucide/svelte/icons/plus"
	import QrCode from "@lucide/svelte/icons/qr-code"
	import ShieldCheck from "@lucide/svelte/icons/shield-check"
	import ShieldOff from "@lucide/svelte/icons/shield-off"
	import Trash from "@lucide/svelte/icons/trash"
	import Choice from "#lib/components/Choice.svelte"
	import CopyButton from "#lib/components/CopyButton.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import RequireTwoStep from "#lib/components/twostep/RequireTwoStep.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { when } from "#lib/format.ts"
	import { roleLabel, ROLES } from "#lib/labels.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { session } from "#lib/state/node.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import { twoStepWords } from "#lib/twostep.ts"
	import type { AppRef, Code, Person, Required } from "#lib/types.ts"
	import CodeQR from "./CodeQR.svelte"
	import PersonDevices from "./PersonDevices.svelte"

	type People = {
		people: Person[]
		apps: AppRef[]
		two_step: Record<string, { authenticator: boolean; passkeys: number }>
		required: Required
	}
	/** What a change hands out once: a password, or a set-up code. */
	type Shown = { title: string; password?: string; code?: Code }
	type Dialogs = "apps" | "role" | "password" | "setup" | "remove" | "two-step" | "devices"

	const list = resource<People>("/api/v1/people")
	const me = $derived(session().data?.id ?? "")
	const apps = $derived(list.data?.apps ?? [])
	const twoStep = $derived(list.data?.two_step ?? {})
	const titleOf = (name: string) => apps.find((app) => app.name === name)?.title ?? name

	let adding = $state(false)
	// Owners have every app, so the form asks which only for a member.
	let addingOwner = $state(false)
	let setup = $state(false)
	// The person a row's action is for, kept while its dialog fades.
	let target = $state<Person | null>(null)
	let dialog = $state<Dialogs | null>(null)
	let shown = $state<Shown | null>(null)
	let showing = $state(false)

	function open(which: Dialogs, person: Person) {
		target = person
		dialog = which
	}
	/** A dialog closing, unless another has opened meanwhile. */
	function close(which: Dialogs, on: boolean) {
		if (!on && dialog === which) dialog = null
	}
	const show = (next: Shown) => {
		shown = next
		showing = true
	}
	const chosenApps = (form: FormData) => apps.map((app) => app.name).filter((name) => form.get(`app-${name}`) === "on")

	async function add(form: FormData) {
		const result = await api<{ person: Person; password?: string; setup?: Code }>("/api/v1/people", {
			method: "POST",
			body: {
				username: field(form, "username"),
				name: field(form, "name"),
				role: field(form, "role"),
				apps: chosenApps(form),
				setup: field(form, "how") === "code",
				current_password: field(form, "current_password"),
			},
		})
		adding = false
		show({ title: result.person.name, password: result.password, code: result.setup })
		await list.refresh()
	}

	async function saveApps(form: FormData) {
		await api(`/api/v1/people/${target!.id}`, { method: "PATCH", body: { apps: chosenApps(form) } })
		dialog = null
		await list.refresh()
	}

	async function changeRole(form: FormData) {
		const person = target!
		await api(`/api/v1/people/${person.id}`, {
			method: "PATCH",
			body: { role: person.role === "owner" ? "member" : "owner", current_password: field(form, "current_password") },
		})
		dialog = null
		await list.refresh()
	}

	async function reset(form: FormData) {
		const person = target!
		const body = { current_password: field(form, "current_password") }
		if (dialog === "setup") {
			const result = await api<{ setup: Code }>(`/api/v1/people/${person.id}/setup-code`, { method: "POST", body })
			show({ title: person.name, code: result.setup })
		} else {
			const result = await api<{ password: string }>(`/api/v1/people/${person.id}/password`, { method: "POST", body })
			show({ title: person.name, password: result.password })
		}
		dialog = null
		await list.refresh()
	}

	async function remove(form: FormData) {
		await api(`/api/v1/people/${target!.id}`, {
			method: "DELETE",
			body: { username: field(form, "username"), current_password: field(form, "current_password") },
		})
		dialog = null
		await list.refresh()
	}

	async function resetTwoStep(form: FormData) {
		await api(`/api/v1/people/${target!.id}/two-step`, {
			method: "DELETE",
			body: { current_password: field(form, "current_password") },
		})
		dialog = null
		await list.refresh()
	}

	const lastHere = (p: Person) => (p.must_change_password ? "Not yet" : (when(p.last_seen) ?? "Not yet"))
	const columns: Column<Person>[] = [
		{ id: "name", header: "Name", value: (p) => p.name, cell: nameCell, class: "font-medium" },
		{ id: "username", header: "Username", value: (p) => p.username, class: "font-mono text-xs" },
		{ id: "role", header: "Role", value: (p) => roleLabel(p.role), facet: {} },
		{ id: "apps", header: "Apps", value: (p) => (p.role === "owner" ? "All" : p.apps.map(titleOf).join(", ") || "None") },
		{ id: "two_step", header: "Two-step", value: (p) => twoStepWords(twoStep[p.id]), facet: {} },
		// Shown in words, sorted by when, Not yet last.
		{
			id: "last_seen",
			header: "Last here",
			value: lastHere,
			sortBy: (p) => (p.must_change_password ? null : p.last_seen),
			searchable: false,
		},
		{ id: "actions", header: "Actions", cell: actionsCell, actions: true },
	]
</script>

{#snippet nameCell(p: Person)}
	{p.name}{#if p.id === me}<span class="font-normal text-muted-foreground">{" (you)"}</span>{/if}
{/snippet}
{#snippet actionsCell(p: Person)}
	<RowActions label="Actions for {p.name}">
		<DropdownMenu.Item onSelect={() => open("devices", p)}>
			<MonitorSmartphone aria-hidden="true" />
			Devices
		</DropdownMenu.Item>
		{#if p.role !== "owner"}
			<DropdownMenu.Item onSelect={() => open("apps", p)}>
				<Boxes aria-hidden="true" />
				Apps
			</DropdownMenu.Item>
		{/if}
		{#if p.id !== me}
			<DropdownMenu.Item onSelect={() => open("role", p)}>
				<ShieldCheck aria-hidden="true" />
				{p.role === "owner" ? "Make member" : "Make owner"}
			</DropdownMenu.Item>
			<DropdownMenu.Item onSelect={() => open("password", p)}>
				<KeyRound aria-hidden="true" />
				Reset password
			</DropdownMenu.Item>
			<DropdownMenu.Item onSelect={() => open("setup", p)}>
				<QrCode aria-hidden="true" />
				Set-up code
			</DropdownMenu.Item>
			{#if twoStepWords(twoStep[p.id]) !== "Off"}
				<DropdownMenu.Item onSelect={() => open("two-step", p)}>
					<ShieldOff aria-hidden="true" />
					Reset two-step sign-in
				</DropdownMenu.Item>
			{/if}
			<DropdownMenu.Item variant="destructive" onSelect={() => open("remove", p)}>
				<Trash aria-hidden="true" />
				Remove
			</DropdownMenu.Item>
		{/if}
	</RowActions>
{/snippet}

{#snippet appBoxes(chosen: string[])}
	<fieldset class="grid gap-1.5">
		<legend class="mb-1.5 text-sm font-medium">Apps</legend>
		{#each apps as app (app.name)}
			<Label class="font-normal">
				<Checkbox name="app-{app.name}" checked={chosen.includes(app.name)} />
				{app.title}
			</Label>
		{/each}
	</fieldset>
{/snippet}

{#if list.data}
	<RequireTwoStep
		required={list.data.required}
		mine={twoStep[me]?.authenticator ?? false}
		onchanged={() => list.refresh()}
	/>
{/if}
<Panel title="People">
	{#snippet action()}
		<Button
			size="sm"
			variant="outline"
			onclick={() => {
				addingOwner = false
				adding = true
			}}
		>
			<Plus aria-hidden="true" />
			Add
		</Button>
	{/snippet}
	<ErrorNote error={list.error} />
	{#if list.data}
		<DataTable
			id="people"
			label="People"
			data={list.data.people}
			{columns}
			rowId={(p) => p.id}
			empty="Nobody yet."
			sort={{ id: "name", desc: false }}
		/>
	{/if}

	<FormDialog bind:open={adding} title="Add a person" submit="Add" action={add}>
		<Field label="Name" name="name" maxlength={100} required />
		<Field
			label="Username"
			name="username"
			hint="Lower case letters, numbers and . _ -"
			autocomplete="off"
			autocapitalize="none"
			spellcheck={false}
			pattern={"[a-z0-9][a-z0-9._\\-]{0,63}"}
			maxlength={64}
			required
		/>
		<Choice name="role" label="Role" options={ROLES} value="member" onchange={(value) => (addingOwner = value === "owner")} />
		{#if !addingOwner}{@render appBoxes(apps.filter((app) => app.name === "chat").map((app) => app.name))}{/if}
		<Choice
			name="how"
			label="Sign-in"
			value={setup ? "code" : "password"}
			onchange={(value) => (setup = value === "code")}
			options={[
				{ value: "password", label: "Password", hint: "Made for them, shown once." },
				{ value: "code", label: "Set-up code", hint: "Their phone scans it, then they choose a password." },
			]}
		/>
		<CurrentPassword />
	</FormDialog>

	{#if target}
		{@const person = target}
		<FormDialog
			bind:open={() => dialog === "apps", (on) => close("apps", on)}
			title="{person.name}'s apps"
			description="Taken away, an app keeps their data, out of their reach."
			submit="Save"
			action={saveApps}
		>
			{@render appBoxes(person.apps)}
		</FormDialog>

		<FormDialog
			bind:open={() => dialog === "role", (on) => close("role", on)}
			title={person.role === "owner" ? `Make ${person.name} a member?` : `Make ${person.name} an owner?`}
			description={person.role === "owner" ? "They stop running the node." : "They run the node, manage people and have every app."}
			submit={person.role === "owner" ? "Make member" : "Make owner"}
			action={changeRole}
		>
			<CurrentPassword />
		</FormDialog>

		<FormDialog
			bind:open={() => dialog === "password", (on) => close("password", on)}
			title="Reset {person.name}'s password"
			description="Signs them out everywhere. They choose a new password."
			submit="Reset"
			action={reset}
		>
			<CurrentPassword />
		</FormDialog>

		<FormDialog
			bind:open={() => dialog === "setup", (on) => close("setup", on)}
			title="Set-up code for {person.name}"
			description="Signs them out everywhere. They choose a new password."
			submit="Show code"
			action={reset}
		>
			<CurrentPassword />
		</FormDialog>

		<FormDialog
			bind:open={() => dialog === "remove", (on) => close("remove", on)}
			title="Remove {person.name}?"
			description="Everything of theirs in every app is deleted."
			submit="Remove"
			destructive
			action={remove}
		>
			<Field
				label="Type {person.username}"
				name="username"
				autocomplete="off"
				autocapitalize="none"
				spellcheck={false}
				required
			/>
			<CurrentPassword />
		</FormDialog>

		<PersonDevices {person} bind:open={() => dialog === "devices", (on) => close("devices", on)} />

		<FormDialog
			bind:open={() => dialog === "two-step", (on) => close("two-step", on)}
			title="Reset {person.name}'s two-step sign-in?"
			description="Turns off their authenticator, removes their passkeys and recovery codes, and signs them out everywhere."
			submit="Reset"
			destructive
			action={resetTwoStep}
		>
			<CurrentPassword />
		</FormDialog>
	{/if}

	<Dialog.Root
		bind:open={showing}
		onOpenChangeComplete={(on) => {
			// Once it has gone, the password or code goes too.
			if (!on) shown = null
		}}
	>
		<Dialog.Content>
			{#if shown}
				<Dialog.Header>
					<Dialog.Title>{shown.title}</Dialog.Title>
					<Dialog.Description>
						{shown.code ? "Their phone scans it with patai." : "Shown once. They change it when they sign in."}
					</Dialog.Description>
				</Dialog.Header>
				{#if shown.password}
					<div class="flex items-center justify-between gap-3 rounded-lg border p-3">
						<code class="font-mono text-lg">{shown.password}</code>
						<CopyButton text={shown.password} />
					</div>
				{/if}
				{#if shown.code}<CodeQR code={shown.code} label="Set-up code" />{/if}
				<Dialog.Footer>
					<Button onclick={() => (showing = false)}>Done</Button>
				</Dialog.Footer>
			{/if}
		</Dialog.Content>
	</Dialog.Root>
</Panel>
