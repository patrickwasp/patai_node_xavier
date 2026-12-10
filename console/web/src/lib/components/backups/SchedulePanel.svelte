<!-- The daily backup: when, in which time zone, and how many are kept. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { type Backups, browserZone } from "#lib/backups.ts"
	import { when } from "#lib/format.ts"
	import { api } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"

	let {
		backups,
		ready,
		onchange,
	}: { backups: Backups; ready: boolean; onchange: (next: Backups) => void } = $props()
	let editing = $state(false)
	const s = $derived(backups.schedule)
	const zone = $derived(s.on ? s.zone : browserZone())
</script>

<Panel id="schedule" title="Schedule">
	<dl class="grid gap-1.5">
		<Row label="Backups">{s.on ? `Daily at ${s.at}` : "Off"}</Row>
		{#if s.on}<Row label="Time zone">{s.zone}</Row>{/if}
		{#if backups.next}<Row label="Next">{when(backups.next)}</Row>{/if}
		<Row label="Kept">{`${s.keep_days} days, ${s.keep_weeks} weeks, ${s.keep_months} months`}</Row>
	</dl>
	<Button variant="outline" disabled={!ready && !s.on} onclick={() => (editing = true)}>Change</Button>
	{#if !ready && !s.on}<Muted>Add a key and choose where backups go first.</Muted>{/if}
	<FormDialog
		bind:open={editing}
		title="Schedule"
		submit="Save"
		action={async (form) => {
			const number = (name: string) => Number(field(form, name))
			onchange(
				await api<Backups>("/api/v1/backups/schedule", {
					method: "PUT",
					body: {
						on: form.get("on") === "on",
						at: field(form, "at"),
						zone: field(form, "zone"),
						keep_days: number("keep_days"),
						keep_weeks: number("keep_weeks"),
						keep_months: number("keep_months"),
					},
				}),
			)
			editing = false
		}}
	>
		<Label class="items-center gap-3 font-normal">
			<Checkbox name="on" checked={s.on || ready} />
			Back up every day
		</Label>
		<div class="grid gap-4 sm:grid-cols-2">
			<Field label="At" name="at" type="time" value={s.at} required />
			<Field label="Time zone" name="zone" value={zone} autocomplete="off" spellcheck={false} required />
		</div>
		<div class="grid grid-cols-3 gap-4">
			<Field label="Days kept" name="keep_days" type="number" min={1} max={90} value={s.keep_days} required />
			<Field label="Weeks" name="keep_weeks" type="number" min={0} max={52} value={s.keep_weeks} required />
			<Field label="Months" name="keep_months" type="number" min={0} max={120} value={s.keep_months} required />
		</div>
		<Muted>
			The newest scheduled backup of each day, week and month is kept; older ones go. Backups made with Run now stay.
		</Muted>
	</FormDialog>
</Panel>
