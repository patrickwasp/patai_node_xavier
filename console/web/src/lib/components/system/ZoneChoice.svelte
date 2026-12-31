<!-- Every time zone this browser knows, found by typing. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { zoneLabel } from "#lib/format.ts"
	import { api, plainError } from "#lib/state/api.ts"

	let { zone, onsaved }: { zone: string; onsaved: (zone: string) => void } = $props()
	const zones = $derived([...new Set([...(Intl.supportedValuesOf?.("timeZone") ?? []), "UTC", zone])].sort())
	// svelte-ignore state_referenced_locally
	let chosen = $state(zone)
	let find = $state("")
	let busy = $state(false)
	let error = $state<string | null>(null)
	let list = $state<HTMLDivElement>()
	$effect(() => {
		list?.querySelector("input:checked")?.scrollIntoView({ block: "center" })
	})
	const wanted = $derived(find.trim().toLowerCase().replace(/\s+/g, "_"))
	const shown = $derived(wanted ? zones.filter((z) => z.toLowerCase().includes(wanted)) : zones)

	async function save() {
		busy = true
		error = null
		try {
			const answer = await api<{ zone: string }>("/api/v1/zone", { method: "PUT", body: { zone: chosen } })
			onsaved(answer.zone)
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}
</script>

<div class="grid gap-4">
	<Dialog.Header>
		<Dialog.Title>Time zone</Dialog.Title>
		<Dialog.Description>Usage and daily limits start again at midnight.</Dialog.Description>
	</Dialog.Header>
	<Input type="search" bind:value={find} placeholder="Find a time zone" aria-label="Find a time zone" autocomplete="off" />
	<div bind:this={list} role="radiogroup" aria-label="Time zones" class="max-h-56 overflow-auto rounded-lg border">
		{#if shown.length === 0}<p class="px-3 py-3 text-sm text-muted-foreground">No match.</p>{/if}
		{#each shown as z (z)}
			<label class="flex min-h-11 cursor-pointer items-center gap-2.5 border-t px-3 text-sm first:border-t-0 hover:bg-muted"
				><input
					type="radio"
					name="zone"
					value={z}
					checked={z === chosen}
					onchange={() => (chosen = z)}
					class="accent-[var(--ink)]"
				/>{zoneLabel(z)}</label
			>
		{/each}
	</div>
	<ErrorNote {error} />
	<Dialog.Footer>
		<Dialog.Close>
			{#snippet child({ props })}<Button {...props} type="button" variant="outline">Cancel</Button>{/snippet}
		</Dialog.Close>
		<Button type="button" disabled={busy || chosen === zone} onclick={save}>{busy ? "Working…" : "Save"}</Button>
	</Dialog.Footer>
</div>
