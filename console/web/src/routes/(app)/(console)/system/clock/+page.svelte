<!-- Clock: the node's time, what sets it, and its time zone. It's set by hand only where no time server answers. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import ZoneChoice from "#lib/components/system/ZoneChoice.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { zoneLabel } from "#lib/format.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import { clockSource, difference, fullTime } from "#lib/system.ts"
	import type { ClockStatus } from "#lib/types.ts"

	const r = resource<ClockStatus>("/api/v1/clock")
	const zone = resource<{ zone: string }>("/api/v1/zone")
	const clock = $derived(r.data)
	// How far the node's clock is from this browser's: what it said, against when its answer came.
	const offset = $derived(clock ? clock.now_ms - r.at : 0)
	let asking = $state<"set" | "zone" | null>(null)
	let unkept = $state(false)

	// Shown to the minute, so looked at a few times in one.
	let now = $state(Date.now())
	$effect(() => {
		const timer = setInterval(() => (now = Date.now()), 5_000)
		return () => clearInterval(timer)
	})
</script>

<PageHead title="Clock" />
<ErrorNote error={r.error ?? zone.error} />
{#if clock}
	{#if !clock.synced && !clock.set}
		<Notice level="warn" title="The node doesn't know the date">
			{#if clock.rtc_lost}It lost the time when it lost power, and no time server answers.{:else}No time server answers.{/if}
		</Notice>
	{/if}
	{#if unkept}<Notice level="warn" title="Set until the next power cut" />{/if}
	<List>
		<Fact label="Time" value={fullTime(now + offset)} />
		{#if difference(offset)}<Fact label="Against your browser" value={difference(offset)} />{/if}
		<Fact label="Set by" value={clockSource(clock)} />
		{#if zone.data}
			<ListRow name="Time zone" value={zoneLabel(zone.data.zone)} onclick={() => (asking = "zone")} />
		{/if}
	</List>
	{#if !clock.synced}
		<div><Button variant="outline" size="lg" onclick={() => (asking = "set")}>Use this browser's time</Button></div>
	{/if}
{/if}

<FormDialog
	bind:open={() => asking === "set", (open) => (asking = open ? "set" : null)}
	title="Set the clock to {fullTime(now)}?"
	description="Your browser's time. A time server takes over when one answers."
	submit="Set the clock"
	action={async (form) => {
		const status = await api<ClockStatus>("/api/v1/clock", {
			method: "PUT",
			body: { time_ms: Date.now(), current_password: field(form, "current_password") },
		})
		r.set(status)
		unkept = status.rtc_written === false || status.floor_saved === false
		asking = null
	}}
>
	<CurrentPassword />
</FormDialog>
{#if zone.data}
	<Dialog.Root bind:open={() => asking === "zone", (open) => (asking = open ? "zone" : null)}>
		<Dialog.Content>
			<ZoneChoice
				zone={zone.data.zone}
				onsaved={(saved) => {
					zone.set({ zone: saved })
					asking = null
				}}
			/>
		</Dialog.Content>
	</Dialog.Root>
{/if}
