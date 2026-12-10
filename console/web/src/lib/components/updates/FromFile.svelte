<!-- An update file sent from this browser, its signature checked by the node, then installed on the owner's word. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { bytes } from "#lib/format.ts"
	import { api, ApiError, plainError, sendFile, startJob, type Upload } from "#lib/state/api.ts"
	import { field, JobRun } from "#lib/state/work.svelte.ts"
	import type { UploadedBundle, Updates } from "#lib/types.ts"

	let { updates, reload, release }: { updates: Updates; reload: () => Promise<void>; release: string } = $props()
	/** How much of the file has gone, 0 to 1, while it's sent. */
	let sent = $state<number | null>(null)
	let error = $state<string | null>(null)
	let asking = $state(false)
	let sending: Upload<UploadedBundle> | null = null
	const run = new JobRun(() => void reload())
	$effect(() => () => run.dispose())
	const upload = $derived(updates.upload)

	async function send(file: File) {
		error = null
		sent = 0
		sending = sendFile<UploadedBundle>("/api/v1/updates/upload", file, (done, total) => (sent = total > 0 ? done / total : 0))
		try {
			await sending.done
			await reload()
		} catch (failure) {
			// Cancelled here: nothing to say.
			if (!(failure instanceof ApiError && failure.code === "cancelled")) error = plainError(failure)
		} finally {
			sending = null
			sent = null
		}
	}

	async function discard() {
		error = null
		try {
			await api("/api/v1/updates/upload", { method: "DELETE" })
		} catch (failure) {
			error = plainError(failure)
		}
		await reload()
	}
</script>

<Panel title="Install from a file">
	<ErrorNote {error} />
	{#if run.job?.state === "failed"}<ErrorNote error={run.job.result || "The install didn't work."} />{/if}
	{#if sent !== null}
		<ProgressBar percent={Math.round(sent * 100)} label="How much of the file has been sent" />
		<Muted>{sent < 1 ? "Sending the file. Stay on this page until it's finished." : "Checking its signature."}</Muted>
		{#if sent < 1}<Button variant="outline" class="justify-self-start" onclick={() => sending?.cancel()}>Cancel</Button>{/if}
	{/if}
	{#if sent === null && upload}
		<p>
			<span class="font-medium">{upload.version}</span> is here, and its signature is good.{" "}<span
				class="text-muted-foreground">{bytes(upload.size)}</span
			>
		</p>
		<div class="flex flex-wrap gap-2">
			<Button disabled={run.busy || updates.busy} onclick={() => (asking = true)}>Install {upload.version}</Button>
			<Button variant="outline" disabled={run.busy || updates.busy} onclick={() => void discard()}>Discard</Button>
		</div>
		<FormDialog
			bind:open={asking}
			title="Install {upload.version}?"
			description="This node runs {release}. It doesn't restart by itself."
			submit="Install"
			action={async (form) => {
				const first = await startJob("/api/v1/updates/upload/install", {
					version: upload.version,
					current_password: field(form, "current_password"),
				})
				asking = false
				await reload()
				void run.follow(first)
			}}
		>
			<CurrentPassword />
		</FormDialog>
	{/if}
	{#if sent === null && !upload}
		<Muted>An update file (.raucb).</Muted>
		<Input
			type="file"
			aria-label="Update file"
			class="h-auto py-2"
			disabled={updates.busy}
			onchange={(event) => {
				const file = event.currentTarget.files?.[0]
				event.currentTarget.value = ""
				if (file) void send(file)
			}}
		/>
	{/if}
</Panel>
