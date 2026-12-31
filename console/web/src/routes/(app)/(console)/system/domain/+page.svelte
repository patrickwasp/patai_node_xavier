<!-- Your own name: a name the owner has for the node, with a certificate browsers trust, in one of two ways. Automatic:
     the node gets one from Let's Encrypt with the owner's DNS credentials and renews it. Their own files: they bring one,
     and replace it themselves. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import AddCertificate from "#lib/components/system/AddCertificate.svelte"
	import CertificateDetails from "#lib/components/system/CertificateDetails.svelte"
	import DomainSetDialog from "#lib/components/system/DomainSetDialog.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { capitalise, when } from "#lib/format.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import { lifeLeft } from "#lib/system.ts"
	import type { CertificateStatus, DomainStatus } from "#lib/types.ts"

	const d = resource<DomainStatus>("/api/v1/domain")
	const c = resource<CertificateStatus>("/api/v1/certificate")
	const domain = $derived(d.data)
	const set = $derived(!!domain && domain.state !== "off")
	const certificate = $derived(c.data)
	const owner = $derived(certificate?.owner ?? null)
	const life = $derived(owner ? lifeLeft(owner) : null)
	let dialog = $state<"set" | "unset" | "add" | "remove" | null>(null)
	const only = (what: typeof dialog) => (open: boolean) => (dialog = open ? what : null)

	// The domain has no event: while it's getting a certificate, it's looked at again by itself.
	$effect(() => {
		if (domain?.state === "getting") return every(() => d.refresh(), 5_000)
	})
</script>

{#snippet manage(change: string, onchange: () => void, onremove: () => void)}
	<span class="flex gap-2">
		<Button size="sm" variant="outline" onclick={onchange}>{change}</Button>
		<Button size="sm" variant="outline" onclick={onremove}>Remove</Button>
	</span>
{/snippet}

{#snippet manageDomain()}{@render manage("Change", () => (dialog = "set"), () => (dialog = "unset"))}{/snippet}
{#snippet manageFiles()}{@render manage("Replace", () => (dialog = "add"), () => (dialog = "remove"))}{/snippet}

<PageHead title="Your own name" />
<ErrorNote error={d.error ?? c.error} />

{#if domain && (domain.available || set)}
	<Section title="Automatic" action={set ? manageDomain : undefined}>
		{#if domain.problem}
			<Notice level={domain.warn ? "bad" : "warn"} title={domain.state === "in_use" ? "Its certificate isn't renewing" : "No certificate yet"}>
				{domain.problem}
			</Notice>
		{/if}
		{#if set && !domain.points_here && domain.addresses.length > 0}
			<Notice level="warn" title="Point {domain.name} at this node">
				<span class="font-mono text-xs select-all">{domain.addresses.join(", ")}</span>
			</Notice>
		{/if}
		<List>
			{#if set}
				<Fact label="Name" mono>
					{#if domain.state === "in_use"}
						<a href="https://{domain.name}/" class="underline underline-offset-4">{domain.name}</a>
					{:else}{domain.name}{/if}
				</Fact>
				<Fact
					label="Certificate"
					value={domain.state === "in_use" ? `Until ${when(domain.not_after)}` : (domain.waiting ?? "Getting one")}
				/>
				{#if domain.renew_at || (domain.state === "in_use" && domain.waiting)}
					<Fact label="Renews" value={domain.waiting ?? when(domain.renew_at)} />
				{/if}
				<Fact label="Points to" value={domain.resolves.join(" ") || "Nothing"} mono={domain.resolves.length > 0} />
			{:else}
				<ListRow
					name="Get a certificate"
					sub="With your DNS provider. The node renews it."
					onclick={() => (dialog = "set")}
				/>
			{/if}
		</List>
	</Section>
{/if}

{#if certificate && (certificate.available || owner)}
	<Section title="Your own files" action={owner || certificate.problem ? manageFiles : undefined}>
		{#if certificate.problem}
			<Notice level="warn" title="Your certificate isn't in use">{capitalise(certificate.problem)}.</Notice>
		{/if}
		{#if owner}
			{#if life?.level}<Notice level={life.level}>{life.text}</Notice>{/if}
			<List><CertificateDetails {owner} /></List>
		{:else if !certificate.problem}
			<List>
				<ListRow name="Add a certificate" sub="You replace it before it runs out." onclick={() => (dialog = "add")} />
			</List>
		{/if}
	</Section>
{/if}

{#if domain && dialog === "set"}
	<DomainSetDialog
		status={domain}
		onclose={() => (dialog = null)}
		ondone={(next) => {
			d.set(next)
			dialog = null
		}}
	/>
{/if}
<FormDialog
	bind:open={() => dialog === "unset", only("unset")}
	title="Stop using {domain?.name ?? 'the name'}?"
	description="The node forgets it and its DNS credentials, and its certificate is revoked."
	submit="Remove"
	destructive
	action={async () => {
		d.set(await api<DomainStatus>("/api/v1/domain", { method: "DELETE" }))
		dialog = null
	}}
/>
{#if dialog === "add"}
	<AddCertificate
		bind:open={() => dialog === "add", only("add")}
		ondone={(next) => {
			dialog = null
			if (c.data) c.set({ ...c.data, owner: next, problem: "" })
		}}
	/>
{/if}
<FormDialog
	bind:open={() => dialog === "remove", only("remove")}
	title="Remove the certificate?"
	description="Its names stop working here at once."
	submit="Remove"
	destructive
	action={async () => {
		await api("/api/v1/certificate/remove", { method: "POST" })
		dialog = null
		await c.refresh()
	}}
/>
