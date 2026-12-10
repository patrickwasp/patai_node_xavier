<!-- Tailscale's settings: the certificate, and logs for Tailscale. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import type { TailscaleStatus } from "#lib/types.ts"

	let {
		status,
		onclose,
		save,
	}: {
		status: TailscaleStatus
		onclose: () => void
		save: (form: FormData, extra: Record<string, unknown>) => Promise<void>
	} = $props()
	// svelte-ignore state_referenced_locally
	let noCertificate = $state(!status.certificate.on)
	// svelte-ignore state_referenced_locally
	let logs = $state(status.logs)
</script>

<FormDialog
	bind:open={() => true, (open) => !open && onclose()}
	title="Tailscale settings"
	submit="Save"
	action={(form) => save(form, { certificate: !noCertificate, logs })}
>
	<label class="flex items-start gap-2 text-sm">
		<Checkbox bind:checked={noCertificate} />
		<span class="grid gap-0.5">
			<span>Don't use a certificate</span>
			<span class="text-muted-foreground">
				Keeps {status.name ?? "the node's tailnet name"} out of public certificate logs. Browsers warn at the tailnet address.
			</span>
		</span>
	</label>
	<label class="flex items-start gap-2 text-sm">
		<Checkbox bind:checked={logs} />
		<span class="grid gap-0.5">
			<span>Send logs to Tailscale</span>
			<span class="text-muted-foreground">
				For Tailscale's support, and tailnets that require network logs. Restarts Tailscale.
			</span>
		</span>
	</label>
	{#if logs && !status.logs}<CurrentPassword />{/if}
</FormDialog>
