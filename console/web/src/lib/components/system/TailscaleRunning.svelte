<!-- The node on its tailnet: its names, its key's expiry, the certificate, and the owner's steps still missing. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Row from "#lib/components/Row.svelte"
	import { duration, when } from "#lib/format.ts"
	import type { TailscaleStatus } from "#lib/types.ts"

	/** How long before the node's key runs out the card says so. */
	const WARN_DAYS = 30
	/** Tailscale's admin console: its DNS page, where MagicDNS and HTTPS are turned on, and its machines. */
	const ADMIN_DNS = "https://login.tailscale.com/admin/dns"
	const ADMIN_MACHINES = "https://login.tailscale.com/admin/machines"

	let { status }: { status: TailscaleStatus } = $props()
	const left = $derived(status.key_expiry ? (Date.parse(status.key_expiry) - Date.now()) / 1000 : null)
	const name = $derived(status.name)
</script>

<dl class="grid gap-1.5">
	{#if status.tailnet}<Row label="Tailnet">{status.tailnet}</Row>{/if}
	{#if name}
		<Row label="Address">
			<a href="https://{name}/" class="font-mono break-all underline underline-offset-4">{name}</a>
		</Row>
	{/if}
	<Row label="Addresses">
		<span class="grid gap-0.5 font-mono text-xs">
			{#each status.addresses as address (address)}<span>{address}</span>{/each}
		</span>
	</Row>
	<Row label="Key expires">
		{#if status.key_expiry}
			<span class="flex flex-wrap gap-x-3">
				{when(status.key_expiry)}
				<a href={ADMIN_MACHINES} target="_blank" rel="noreferrer" class="underline underline-offset-4">Turn off expiry</a>
			</span>
		{:else}
			Never
		{/if}
	</Row>
	<Row label="Certificate">
		{status.certificate.in_use
			? `Tailscale's, until ${when(status.certificate.not_after)}`
			: status.certificate.on
				? "Not yet"
				: "The node's own"}
	</Row>
</dl>
{#if status.certificate.on && !status.https}
	<!-- The owner's step in Tailscale's admin console. The card goes on by itself once it's done. -->
	<Notice level="warn" title="Turn on MagicDNS and HTTPS for your tailnet">
		<span class="grid gap-1">
			<span>{name ?? "The node's tailnet name"} will be public in certificate logs.</span>
			<a href={ADMIN_DNS} target="_blank" rel="noreferrer" class="underline underline-offset-4">Open DNS settings</a>
		</span>
	</Notice>
{/if}
{#if status.certificate.on && status.https && !status.certificate.in_use && !status.certificate.problem}
	<Muted>Getting a certificate…</Muted>
{/if}
{#if status.expired}
	<Notice level="bad" title="The node's key has run out">
		Sign in again, or extend it in Tailscale's admin console.
	</Notice>
{/if}
{#if !status.expired && left !== null && left < WARN_DAYS * 86_400}
	<Notice level="warn" title="The node's key runs out in {duration(left)}">
		Turn off key expiry for this node in Tailscale's admin console, or it leaves the tailnet then.
	</Notice>
{/if}
{#if status.certificate.on && status.https && status.certificate.problem}
	<Notice level="warn">{status.certificate.problem}</Notice>
{/if}
{#each status.health as message (message)}<Notice level="warn">{message}</Notice>{/each}
{#if status.tailnet}<Muted>Each phone needs Tailscale, signed in to {status.tailnet}.</Muted>{/if}
