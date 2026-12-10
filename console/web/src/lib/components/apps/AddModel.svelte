<!-- An owner's own model for a service: from an address the node downloads, or a file sent from this computer, with how
     much has been sent and Cancel to stop it. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { FORMAT_NAMES } from "#lib/apps.ts"
	import { api, FormError, sendFile, type Upload } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { WorkloadStack } from "#lib/types.ts"

	let { stack, onadded }: { stack: WorkloadStack; onadded: () => Promise<void> } = $props()

	let open = $state(false)
	let from = $state("address")
	/** How much of the file has been sent, 0 to 1, while it's being sent. */
	let sent = $state<number | null>(null)
	let upload: Upload<unknown> | null = null

	const formats = $derived(stack.formats.map((form) => FORMAT_NAMES[form]).filter(Boolean))
	const kinds = $derived(formats.map((form) => form.label).join(" or "))
	const extensions = $derived(formats.map((form) => form.extension).join(","))
	const base = $derived(`/api/v1/workloads/${encodeURIComponent(stack.name)}/models`)

	function setOpen(next: boolean) {
		open = next
		sent = null
		// Closed while a file is on its way: it stops there.
		if (!next) upload?.cancel()
	}

	async function add(form: FormData) {
		if (from === "address") {
			const url = field(form, "url").trim()
			const name = field(form, "name").trim() || decodeURIComponent(url.split("?")[0].split("/").pop() ?? "")
			await api(base, { method: "POST", body: { name, url } })
		} else {
			const file = form.get("file")
			if (!(file instanceof File) || file.size === 0) throw new FormError("Choose a file.")
			// Before it's sent: a model can take a long time to arrive only to be refused for its name.
			if (!formats.some((format) => file.name.endsWith(format.extension))) {
				throw new FormError(`Its name has to end in ${formats.map((format) => format.extension).join(" or ")}.`)
			}
			sent = 0
			upload = sendFile(
				`${base}/upload/${encodeURIComponent(file.name)}`,
				file,
				(done, total) => (sent = done / total),
				"PUT",
			)
			try {
				await upload.done
			} finally {
				upload = null
				sent = null
			}
		}
		open = false
		await onadded()
	}
</script>

<Button size="sm" variant="outline" onclick={() => setOpen(true)}>Add a model</Button>
<FormDialog
	bind:open={() => open, setOpen}
	title="Add a model to {stack.title}"
	description="{kinds} only."
	submit="Add it"
	action={add}
>
	<Choice
		name="from"
		label="From"
		bind:value={from}
		options={[
			{ value: "address", label: "An address", hint: "The node downloads it." },
			{ value: "file", label: "A file", hint: "From this computer." },
		]}
	/>
	{#if from === "address"}
		<Field label="Address" name="url" type="url" inputmode="url" placeholder="https://" required />
		<Field label="Name" name="name" placeholder="From the address, ending in {formats[0]?.extension ?? ''}" />
	{:else}
		<Input name="file" type="file" accept={extensions} aria-label="Model file" class="h-auto py-2" required />
	{/if}
	{#if sent !== null}<ProgressBar percent={Math.round(sent * 100)} label="How much of the file has been sent" />{/if}
</FormDialog>
