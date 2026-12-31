<!-- An update file sent from this browser, its signature checked by the node, then installed on the owner's word. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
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
	const working = $derived(run.busy || updates.busy)
	let file = $state<HTMLInputElement>()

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

<Section title="From a file">
	<ErrorNote error={error ?? (run.job?.state === "failed" ? run.job.result || "The install didn't work." : null)} />
	<List>
		{#if sent !== null}
			<div class="grid gap-2 px-4 py-3">
				<div class="flex min-h-9 items-center justify-between gap-3">
					<span role="status">{sent < 1 ? "Sending. Stay on this page." : "Checking its signature"}</span>
					{#if sent < 1}<Button size="sm" variant="outline" onclick={() => sending?.cancel()}>Cancel</Button>{/if}
				</div>
				<ProgressBar percent={Math.round(sent * 100)} label="How much of the file has been sent" />
			</div>
		{:else if upload}
			<ListRow name={upload.version} sub="Its signature is good · {bytes(upload.size)}">
				{#snippet end()}
					<span class="flex gap-2">
						<Button size="sm" variant="outline" disabled={working} onclick={() => void discard()}>Discard</Button>
						<Button size="sm" disabled={working} onclick={() => (asking = true)}>Install</Button>
					</span>
				{/snippet}
			</ListRow>
		{:else}
			<ListRow name="Install a file" sub="An update file (.raucb)" disabled={working} onclick={() => file?.click()} />
		{/if}
	</List>
</Section>
<input
	bind:this={file}
	type="file"
	accept=".raucb"
	aria-label="Update file"
	class="hidden"
	onchange={(event) => {
		const chosen = event.currentTarget.files?.[0]
		event.currentTarget.value = ""
		if (chosen) void send(chosen)
	}}
/>
{#if upload}
	<FormDialog
		bind:open={asking}
		title="Install {upload.version}?"
		description="This node runs {release}. The new one starts at the next restart."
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
