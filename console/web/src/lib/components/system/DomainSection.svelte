<!-- Your own domain (docs/console.md, Remote access): a name the owner has, a certificate the node gets for it from
     Let's Encrypt by DNS-01 with the owner's DNS credentials, and renews itself. Under More, below Tailscale. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Row from "#lib/components/Row.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { when } from "#lib/format.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import type { DomainStatus } from "#lib/types.ts"
	import DomainSetDialog from "./DomainSetDialog.svelte"

	const r = resource<DomainStatus>("/api/v1/domain")
	const status = $derived(r.data)
	let dialog = $state<"set" | "remove" | null>(null)
	const set = $derived(!!status && status.state !== "off")
	const name = $derived(status?.name ?? "")
	// The domain has no event: while it's getting a certificate, it's looked at again by itself.
	$effect(() => {
		if (status?.state === "getting") return every(() => r.refresh(), 5_000)
	})
</script>

{#if !status || status.available}
	<details open={set} class="grid gap-3 border-t pt-3 text-sm">
		<summary class="cursor-pointer text-muted-foreground">More</summary>
		<div class="mt-3 grid gap-3">
			<p class="font-medium">Your own domain</p>
			<ErrorNote error={r.error} />
			{#if !status && !r.error}<Spinner />{/if}
			{#if status && !set}
				<Muted>A name you own. Needs your DNS provider's API token.</Muted>
				<div><Button variant="outline" onclick={() => (dialog = "set")}>Set up</Button></div>
			{/if}
			{#if status && set}
				<dl class="grid gap-1.5">
					<Row label="Name">
						{#if status.state === "in_use"}
							<a href="https://{name}/" class="font-mono break-all underline underline-offset-4">{name}</a>
						{:else}
							<span class="font-mono break-all">{name}</span>
						{/if}
					</Row>
					<Row label="Certificate">
						{status.state === "in_use" ? `Let's Encrypt's, until ${when(status.not_after)}` : "Not yet"}
					</Row>
					{#if status.renew_at}<Row label="Renews">{when(status.renew_at)}</Row>{/if}
					<Row label="Points to">
						<span class="grid gap-0.5 font-mono text-xs">
							{#each status.resolves as address (address)}<span>{address}</span>{:else}Nothing{/each}
						</span>
					</Row>
				</dl>
				{#if status.state === "getting" && !status.problem && !status.waiting}<Muted>Getting a certificate…</Muted>{/if}
				{#if status.waiting}<Muted>{status.waiting}</Muted>{/if}
				{#if status.problem}
					<Notice level={status.warn ? "bad" : "warn"} title={status.state === "in_use" ? "Renewal failing" : undefined}>
						{status.problem}
					</Notice>
				{/if}
				{#if !status.points_here && status.addresses.length > 0}
					<Notice level="warn" title="Point {name} at this node">
						<span class="font-mono text-xs">{status.addresses.join(", ")}</span>
					</Notice>
				{/if}
				<div class="flex flex-wrap gap-2">
					<Button variant="outline" onclick={() => (dialog = "set")}>Change</Button>
					<Button variant="outline" onclick={() => (dialog = "remove")}>Remove</Button>
				</div>
			{/if}
		</div>
		{#if status && dialog === "set"}
			<DomainSetDialog
				{status}
				onclose={() => (dialog = null)}
				ondone={(next) => {
					r.set(next)
					dialog = null
				}}
			/>
		{/if}
		<FormDialog
			bind:open={() => dialog === "remove", (open) => (dialog = open ? "remove" : null)}
			title="Stop using {status?.name ?? 'the domain'}?"
			description="The node forgets the name and its DNS credentials, and revokes the certificate."
			submit="Remove"
			destructive
			action={async () => {
				r.set(await api<DomainStatus>("/api/v1/domain", { method: "DELETE" }))
				dialog = null
			}}
		/>
	</details>
{/if}
