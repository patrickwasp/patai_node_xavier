<!-- The node on its owner's Tailscale network: the steps still theirs to do, then its name, addresses, key and
     certificate. -->
<script lang="ts">
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import { duration, when } from "#lib/format.ts"
	import type { TailscaleStatus } from "#lib/types.ts"

	/** How long before the node's key runs out the page says so. */
	const WARN_DAYS = 30
	/** Tailscale's admin console: its DNS page, where MagicDNS and HTTPS are turned on, and its machines. */
	const ADMIN_DNS = "https://login.tailscale.com/admin/dns"
	const ADMIN_MACHINES = "https://login.tailscale.com/admin/machines"

	let { status }: { status: TailscaleStatus } = $props()
	const left = $derived(status.key_expiry ? (Date.parse(status.key_expiry) - Date.now()) / 1000 : null)
	const certificate = $derived(status.certificate)
</script>

{#if status.expired}
	<Notice level="bad" title="The node's key ran out">Sign out, then sign in again.</Notice>
{:else if left !== null && left < WARN_DAYS * 86_400}
	<Notice level="warn" title="The node's key runs out in {duration(left)}">
		<a href={ADMIN_MACHINES} target="_blank" rel="noreferrer" class="underline underline-offset-4">Turn off key expiry in Tailscale</a>
	</Notice>
{/if}
{#if certificate.on && !status.https}
	<!-- The owner's step in Tailscale's admin console. The page goes on by itself once it's done. -->
	<Notice level="warn" title="Turn on MagicDNS and HTTPS in Tailscale">
		<span class="grid gap-1">
			<span>{status.name ?? "The node's Tailscale name"} will be public in certificate logs.</span>
			<a href={ADMIN_DNS} target="_blank" rel="noreferrer" class="underline underline-offset-4">Open Tailscale's DNS settings</a>
		</span>
	</Notice>
{:else if certificate.on && certificate.problem}
	<Notice level="warn" title="No certificate yet">{certificate.problem}</Notice>
{/if}
{#each status.health as message (message)}<Notice level="warn">{message}</Notice>{/each}

<Section title="In use" note={status.tailnet ? `Each phone and computer needs Tailscale, signed in to ${status.tailnet}.` : undefined}>
	<List>
		{#if status.tailnet}<Fact label="Signed in to" value={status.tailnet} />{/if}
		{#if status.name}
			<Fact label="Name" mono>
				<a href="https://{status.name}/" class="underline underline-offset-4">{status.name}</a>
			</Fact>
		{/if}
		<Fact label="Addresses" value={status.addresses.join(" ")} mono />
		<Fact label="Key runs out" value={status.key_expiry ? when(status.key_expiry) : "Never"} />
		<Fact
			label="Certificate"
			value={certificate.in_use ? `Until ${when(certificate.not_after)}` : certificate.on ? "Getting one" : "Off"}
		/>
	</List>
</Section>
