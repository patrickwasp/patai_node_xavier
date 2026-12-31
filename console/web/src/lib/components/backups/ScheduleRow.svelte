<!-- The row of the daily backup, and the form of when, in which time zone, and how many are kept. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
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

<ListRow
	name="Schedule"
	sub={s.on ? `Daily at ${s.at}${backups.next ? ` · Next ${when(backups.next)}` : ""}` : "Off"}
	disabled={!ready && !s.on}
	onclick={() => (editing = true)}
/>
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
		The newest of each day, week and month is kept. Those you make yourself stay.
	</Muted>
</FormDialog>
