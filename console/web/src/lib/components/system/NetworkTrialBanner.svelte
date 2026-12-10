<!-- A network change being tried, on every page, for owners: Applying → keep or undo before it goes back → how it
     ended. It follows the change when this page loses the node, and says where the node went. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { networkSummary } from "#lib/labels.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { clock, network, NETWORK, portLabel, reachedThrough } from "#lib/state/network.svelte.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import type { NetworkStatus } from "#lib/types.ts"

	const r = resource<NetworkStatus>(NETWORK)
	// Each new answer, from the first data, an event or a look, is taken in.
	$effect(() => {
		if (r.data) network.take(r.data)
	})
	// While a change is tried, or the node was lost, look every 3 s: events may not reach this page meanwhile.
	$effect(() => {
		if (!network.trial && !network.lost) return
		return every(() => network.look(), 3_000)
	})
	let now = $state(Date.now())
	$effect(() => {
		if (!network.trial) return
		const timer = setInterval(() => (now = Date.now()), 1000)
		return () => clearInterval(timer)
	})

	let busy = $state(false)
	let error = $state<string | null>(null)
	async function decide(verb: "keep" | "undo") {
		const trial = network.trial
		if (!trial) return
		busy = true
		error = null
		try {
			await api(`/api/v1/network/${verb}`, { method: "POST", body: { id: trial.id } })
			await network.look()
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}

	const trial = $derived(network.trial)
	const left = $derived((network.deadline - now) / 1000)
	const port = $derived(trial ? network.status?.ports.find((item) => item.id === trial.port) : undefined)
	const elsewhere = $derived(Boolean(port && network.status?.via && !reachedThrough(port, network.status.via)))
	const ended = $derived.by(() => {
		const last = network.ended
		if (!last) return null
		const label = portLabel(network.status, last.port)
		return {
			kept: { level: "good" as const, text: `The change to ${label} is kept.` },
			undone: { level: "unknown" as const, text: `The change to ${label} was undone.` },
			"went back": { level: "warn" as const, text: `Nobody kept the change to ${label}, so the node went back to how it was.` },
		}[last.outcome]
	})
	const fingerprint = $derived(identity().data?.fingerprint)
</script>

{#if trial && network.lost}
	<Notice level="warn" title="This page lost the node">
		<div class="grid gap-2">
			<p>
				That's expected if its address changed. To keep the change, open the node at its new address, sign in and keep
				it there {left > 0 ? `within ${clock(left)}` : "now"}:
			</p>
			<ul class="grid gap-1">
				{#each trial.urls as url (url)}
					<li><a href={url} class="font-mono break-all underline underline-offset-4">{url}</a></li>
				{/each}
			</ul>
			{#if fingerprint}
				<p>
					Your browser will warn about the certificate there too. It's the node if the fingerprint is
					<code class="font-mono text-xs break-all">{fingerprint}</code>.
				</p>
			{/if}
			<p>
				{left > 0
					? "If nobody keeps it, the node goes back by itself, and this page carries on."
					: "If it was kept, the node is at the new address. If not, it's going back, and this page carries on when it answers."}
			</p>
		</div>
	</Notice>
{:else if trial}
	<Notice level="warn" title="Keep the change to {port?.label ?? trial.port}?">
		<div class="grid gap-2">
			<p>
				{networkSummary(trial.setting)}.
				{trial.reverting
					? "The node is going back to how it was."
					: trial.applied
						? `Unless you keep it, the node goes back to how it was in ${clock(left)}.`
						: "The node is making the change."}
			</p>
			{#if trial.applied && elsewhere}
				<p>You're reaching the node through another port, so this page doesn't show that {port?.label} works.</p>
			{/if}
			<ErrorNote {error} />
			<div class="flex flex-wrap gap-2">
				<Button onclick={() => decide("keep")} disabled={busy || !trial.applied || trial.reverting}>Keep it</Button>
				<Button variant="outline" onclick={() => decide("undo")} disabled={busy}>Undo now</Button>
			</div>
		</div>
	</Notice>
{:else if ended}
	<Notice level={ended.level} title={ended.text}>
		<Button variant="outline" size="sm" onclick={() => network.dismiss()}>Dismiss</Button>
	</Notice>
{/if}
