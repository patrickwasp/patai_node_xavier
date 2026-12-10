<!-- The owner's own certificate for a name that points at the node, beside the node's own. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { capitalise } from "#lib/format.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { lifeLeft } from "#lib/system.ts"
	import type { CertificateStatus } from "#lib/types.ts"
	import AddCertificate from "./AddCertificate.svelte"
	import CertificateDetails from "./CertificateDetails.svelte"

	const r = resource<CertificateStatus>("/api/v1/certificate")
	const status = $derived(r.data)
	let adding = $state(false)
	let removing = $state(false)
	const owner = $derived(status?.owner ?? null)
	const life = $derived(owner ? lifeLeft(owner) : null)
</script>

<Panel id="certificate" title="Certificate">
	<ErrorNote error={r.error} />
	{#if status && !owner}
		<Muted>Browsers warn because the node made its own certificate. Add one for a name that points here.</Muted>
	{/if}
	{#if status?.problem}
		<Notice level="warn" title="The certificate kept here isn't in use">
			{capitalise(status.problem)}. The node's own certificate answers everywhere until one is added again.
		</Notice>
	{/if}
	{#if owner}
		<CertificateDetails {owner} />
		{#if life?.level}<Notice level={life.level === "bad" ? "bad" : "warn"}>{life.text}</Notice>{/if}
		{#if (owner.unused ?? []).length > 0}
			<Muted>Also named in it, but answered with the node's own certificate: {owner.unused.join(", ")}.</Muted>
		{/if}
		<Muted>The node's addresses and its .local name keep its own certificate, whose fingerprint is on its screen.</Muted>
	{/if}
	{#if status && status.available}
		<div class="flex flex-wrap gap-2">
			<Button variant="outline" onclick={() => (adding = true)}>{owner ? "Replace it" : "Add a certificate"}</Button>
			{#if owner || status.problem}<Button variant="outline" onclick={() => (removing = true)}>Remove it</Button>{/if}
		</div>
	{/if}
	{#if adding}
		<AddCertificate
			bind:open={adding}
			ondone={(next) => {
				adding = false
				if (r.data) r.set({ ...r.data, owner: next, problem: "" })
			}}
		/>
	{/if}
	<FormDialog
		bind:open={removing}
		title="Remove the certificate?"
		description="Its names stop working here at once. The node's addresses and its .local name carry on as they are."
		submit="Remove it"
		destructive
		action={async () => {
			await api("/api/v1/certificate/remove", { method: "POST" })
			removing = false
			await r.refresh()
		}}
	/>
</Panel>
