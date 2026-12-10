<!-- Where backups go: each kind's own fields. An SFTP server's key is shown to check the first time; the node tests
     the place with a small file before it's kept. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import CopyButton from "#lib/components/CopyButton.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { type Backups, type Kind, KINDS, type Scanned } from "#lib/backups.ts"
	import { api, FormError, plainError } from "#lib/state/api.ts"
	import { field, Submit } from "#lib/state/work.svelte.ts"
	import DiskPicker from "./DiskPicker.svelte"

	let {
		backups,
		onsaved,
		oncancel,
	}: { backups: Backups; onsaved: (next: Backups) => void; oncancel: () => void } = $props()
	// svelte-ignore state_referenced_locally
	let kind = $state<Kind>(backups.destination?.kind ?? "disk")
	let scanned = $state<Scanned | null>(null)
	// svelte-ignore state_referenced_locally
	let unitKey = $state(backups.destination?.unit_key ?? false)
	// svelte-ignore state_referenced_locally
	let sshKey = $state(backups.ssh_key)
	const same = $derived(backups.destination?.kind === kind ? backups.destination : undefined)
	const secretHint = $derived(same?.has_secret ? "Leave empty to keep the one set." : undefined)
	const off = { autocomplete: "off", spellcheck: false } as const

	const save = new Submit(async (form) => {
		const body: Record<string, unknown> = {
			kind,
			folder: field(form, "folder"),
			current_password: field(form, "current_password"),
		}
		for (const name of ["endpoint", "region", "bucket", "access_key", "host", "share", "domain", "user", "url", "secret", "disk", "disk_name"]) {
			if (form.has(name)) body[name] = field(form, name)
		}
		body.path_style = form.get("path_style") === "on"
		if (kind === "sftp") {
			const host = String(body.host)
			body.unit_key = unitKey
			if (scanned?.host === host && form.get("trust_host_key") === "on") {
				body.host_key = scanned.host_key
			} else if (same?.host === host && same.host_key) {
				body.host_key = same.host_key
			} else {
				scanned = {
					host,
					...(await api<Omit<Scanned, "host">>("/api/v1/backups/host-key", { method: "POST", body: { host } })),
				}
				throw new FormError("Check the server's key, then save.")
			}
		}
		onsaved(await api<Backups>("/api/v1/backups/destination", { method: "PUT", timeoutMs: 120_000, body }))
	})

	async function makeKey() {
		try {
			const made = await api<{ public: string }>("/api/v1/backups/ssh-key", { method: "POST" })
			sshKey = made.public
		} catch (failure) {
			save.error = plainError(failure)
		}
	}
</script>

<form class="grid gap-4" onsubmit={save.onsubmit}>
	<Dialog.Header>
		<Dialog.Title>Where backups go</Dialog.Title>
		<Dialog.Description>Tested with a small file before it's kept.</Dialog.Description>
	</Dialog.Header>
	<Choice
		name="kind"
		label="Kind"
		options={KINDS}
		value={kind}
		onchange={(value) => {
			kind = value as Kind
			scanned = null
		}}
	/>
	{#if kind === "disk"}<DiskPicker chosen={same?.disk} />{/if}
	{#if kind === "smb"}
		<div class="grid gap-4 sm:grid-cols-2">
			<Field label="Server" name="host" value={same?.host} placeholder="192.168.1.20" {...off} required />
			<Field label="Share" name="share" value={same?.share} placeholder="backups" {...off} required />
		</div>
		<Field label="Folder" name="folder" value={same?.folder ?? "patai"} {...off} />
		<div class="grid gap-4 sm:grid-cols-2">
			<Field label="User" name="user" value={same?.user} {...off} required />
			<Field
				label="Password"
				name="secret"
				type="password"
				autocomplete="off"
				hint={secretHint}
				required={!same?.has_secret}
			/>
		</div>
		<Field label="Domain" name="domain" value={same?.domain} hint="Usually empty." {...off} />
	{/if}
	{#if kind === "sftp"}
		<div class="grid gap-4 sm:grid-cols-2">
			<Field
				label="Server"
				name="host"
				value={same?.host}
				placeholder="u123456.your-storagebox.de:23"
				{...off}
				required
			/>
			<Field label="User" name="user" value={same?.user} {...off} required />
		</div>
		<Field label="Folder" name="folder" value={same?.folder ?? "patai"} {...off} />
		<Label class="items-center gap-3 font-normal">
			<Checkbox bind:checked={unitKey} />
			Sign in with the node's key
		</Label>
		{#if unitKey}
			{#if sshKey}
				<div class="grid gap-1.5">
					<p class="text-sm font-medium">The node's key, for the server's authorized_keys</p>
					<code class="rounded-md bg-muted p-2 font-mono text-xs break-all">{sshKey}</code>
					<CopyButton text={sshKey} />
				</div>
			{:else}
				<Button type="button" variant="outline" onclick={makeKey}>Add the node's key</Button>
			{/if}
		{:else}
			<Field
				label="Password"
				name="secret"
				type="password"
				autocomplete="off"
				hint={secretHint}
				required={!same?.has_secret}
			/>
		{/if}
		{#if scanned}
			<div class="grid gap-2 rounded-lg border p-3">
				<p class="text-sm font-medium">The server's key</p>
				<code class="font-mono text-xs break-all">{scanned.fingerprint}</code>
				<Label class="items-center gap-3 font-normal">
					<Checkbox name="trust_host_key" required />
					It's the server's own
				</Label>
			</div>
		{/if}
	{/if}
	{#if kind === "webdav"}
		<Field
			label="Address"
			name="url"
			value={same?.url}
			placeholder="https://cloud.example.com/remote.php/dav/files/me/"
			{...off}
			required
		/>
		<Field label="Folder" name="folder" value={same?.folder ?? "patai"} {...off} />
		<div class="grid gap-4 sm:grid-cols-2">
			<Field label="User" name="user" value={same?.user} {...off} />
			<Field label="Password" name="secret" type="password" autocomplete="off" hint={secretHint} />
		</div>
	{/if}
	{#if kind === "s3"}
		<Field
			label="Address"
			name="endpoint"
			value={same?.endpoint}
			placeholder="https://s3.eu-central-003.backblazeb2.com"
			{...off}
			required
		/>
		<div class="grid gap-4 sm:grid-cols-2">
			<Field label="Bucket" name="bucket" value={same?.bucket} {...off} required />
			<Field label="Region" name="region" value={same?.region} placeholder="us-east-1" {...off} />
		</div>
		<Field label="Folder" name="folder" value={same?.folder ?? "patai"} hint="Empty for the top." {...off} />
		<Field label="Access key" name="access_key" value={same?.access_key} {...off} required />
		<Field
			label="Secret key"
			name="secret"
			type="password"
			autocomplete="off"
			hint={secretHint}
			required={!same?.has_secret}
		/>
		<Label class="items-center gap-3 font-normal">
			<Checkbox name="path_style" checked={same?.path_style ?? true} />
			Bucket in the path, not the host name
		</Label>
	{/if}
	<CurrentPassword />
	<ErrorNote error={save.error} />
	<Dialog.Footer>
		<Button type="button" variant="outline" onclick={oncancel}>Cancel</Button>
		<Button type="submit" disabled={save.busy}>{save.busy ? "Testing…" : "Test and save"}</Button>
	</Dialog.Footer>
</form>
