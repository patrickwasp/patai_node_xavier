<!-- An owner's certificate and key, checked as soon as both are chosen. Nothing changes until the owner says so. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { api, FormError, plainError } from "#lib/state/api.ts"
	import { lifeLeft } from "#lib/system.ts"
	import type { OwnerCertificate } from "#lib/types.ts"
	import CertificateDetails from "./CertificateDetails.svelte"

	let { open = $bindable(true), ondone }: { open?: boolean; ondone: (owner: OwnerCertificate) => void } = $props()
	const id = $props.id()
	let chain = $state("")
	let key = $state("")
	let preview = $state<OwnerCertificate | null>(null)
	let problem = $state<string | null>(null)
	const life = $derived(preview ? lifeLeft(preview) : null)

	// What it would do, as soon as both files are here.
	$effect(() => {
		preview = null
		problem = null
		if (!chain || !key) return
		let current = true
		api<OwnerCertificate>("/api/v1/certificate/check", { method: "POST", body: { chain, key } })
			.then((owner) => {
				if (current) preview = owner
			})
			.catch((failure) => {
				if (current) problem = plainError(failure)
			})
		return () => {
			current = false
		}
	})

	async function readFile(input: HTMLInputElement): Promise<string> {
		const file = input.files?.[0]
		return file ? file.text() : ""
	}
</script>

<FormDialog
	bind:open
	title="Add a certificate"
	description="For a name that points at this node, as PEM files."
	submit="Use this certificate"
	action={async () => {
		if (!preview) throw new FormError(problem ?? "Choose both files first.")
		ondone(await api<OwnerCertificate>("/api/v1/certificate", { method: "PUT", body: { chain, key } }))
	}}
>
	<div class="grid gap-1.5">
		<Label for="{id}-chain">Certificate and chain</Label>
		<Input
			id="{id}-chain"
			name="chain"
			type="file"
			accept=".pem,.crt,.cer,.txt"
			onchange={(event) => void readFile(event.currentTarget).then((text) => (chain = text))}
			required
		/>
	</div>
	<div class="grid gap-1.5">
		<Label for="{id}-key">Private key</Label>
		<Input
			id="{id}-key"
			name="key"
			type="file"
			accept=".pem,.key,.txt"
			aria-describedby="{id}-key-hint"
			onchange={(event) => void readFile(event.currentTarget).then((text) => (key = text))}
			required
		/>
		<p id="{id}-key-hint" class="text-xs text-muted-foreground">
			Without a passphrase. Use one made for this node alone: a stolen node gives it up.
		</p>
	</div>
	<ErrorNote error={problem} />
	{#if preview}
		<div class="grid gap-3">
			<List><CertificateDetails owner={preview} /></List>
			{#if preview.dates_unsure}
				<Notice level="warn">
					The node's clock may be wrong, so it couldn't check the dates. Browsers check them with their own.
				</Notice>
			{/if}
			{#if life?.level}<Notice level="warn">{life.text}</Notice>{/if}
		</div>
	{/if}
</FormDialog>
