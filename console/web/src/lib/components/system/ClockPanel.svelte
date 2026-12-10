<!-- The node's clock against this browser's, who set it, its time zone, and setting it where no time server answers. -->
<script lang="ts">
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import { clockSource, difference, fullTime } from "#lib/system.ts"
	import type { ClockStatus } from "#lib/types.ts"
	import TimeZone from "./TimeZone.svelte"

	const r = resource<ClockStatus>("/api/v1/clock")
	const clock = $derived(r.data)
	// How far the node's clock is from this browser's: what it said, against when its answer came. A new answer comes
	// with each event.
	const offset = $derived(clock ? clock.now_ms - r.at : 0)
	let asking = $state(false)
	let unkept = $state<string | null>(null)

	// Ticks once a second while it's shown.
	let now = $state(Date.now())
	$effect(() => {
		const timer = setInterval(() => (now = Date.now()), 1_000)
		return () => clearInterval(timer)
	})
</script>

<Panel id="clock" title="Clock">
	<ErrorNote error={r.error} />
	{#if clock}
		<dl class="grid gap-1.5">
			<Row label="Node's time"><span class="tabular-nums">{fullTime(now + offset)}</span></Row>
			<Row label="Set by">{clockSource(clock)}</Row>
			<TimeZone />
		</dl>
		<Muted>{difference(offset)}</Muted>
		{#if !clock.synced && clock.rtc_lost}
			<Notice level="warn" title="The node lost the time when it last lost power">
				Its clock battery is missing or flat, and no time server answers.
			</Notice>
		{/if}
		{#if unkept}<Notice level="warn">The node's clock is set, but {unkept}, so a power cut may lose it.</Notice>{/if}
		{#if !clock.synced}
			<Button variant="outline" onclick={() => (asking = true)}>Set it to this browser's time</Button>
		{/if}
	{/if}
	<FormDialog
		bind:open={asking}
		title="Set the node's clock?"
		submit="Set the clock"
		action={async (form) => {
			const status = await api<ClockStatus>("/api/v1/clock", {
				method: "PUT",
				body: { time_ms: Date.now(), current_password: field(form, "current_password") },
			})
			r.set(status)
			const lost = [
				status.rtc_written === false && "its battery-backed clock didn't take it",
				status.floor_saved === false && "the node couldn't save it",
			].filter(Boolean)
			unkept = lost.length > 0 ? lost.join(" and ") : null
			asking = false
		}}
	>
		{#snippet description()}
			To your browser's time, {fullTime(now)}, so check that it's right. If a time server answers the node later, it
			takes over.
		{/snippet}
		<CurrentPassword />
	</FormDialog>
</Panel>
