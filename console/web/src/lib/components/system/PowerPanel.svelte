<!-- Power mode, restarting and shutting down, together. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Picker from "#lib/components/Picker.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import { byPower, modeHint, modeName } from "#lib/system.ts"
	import type { PowerStatus } from "#lib/types.ts"
	import RestartButton from "./RestartButton.svelte"
	import ShutdownButton from "./ShutdownButton.svelte"

	let {
		onrestart,
		restartError,
		onshutdown,
		shutdownError,
	}: { onrestart: () => void; restartError: string | null; onshutdown: () => void; shutdownError: string | null } =
		$props()

	const r = resource<PowerStatus>("/api/v1/power-mode")
	const status = $derived(r.data)
	let asking = $state(false)
	let chosen = $state<string | null>(null)
	const current = $derived(status?.modes.find((mode) => mode.id === status.current))
	const kept = $derived(status?.modes.find((mode) => mode.id === status.saved))
	const pick = $derived(status?.modes.find((mode) => String(mode.id) === chosen))
</script>

<Panel id="power" title="Power">
	<ErrorNote error={r.error} />
	<ErrorNote error={restartError} />
	<ErrorNote error={shutdownError} />
	{#if status}
		<dl class="grid gap-1.5">
			<Row label="Power mode">{current ? modeName(current, status.default) : "Not known"}</Row>
			{#if kept && kept.id !== current?.id}<Row label="At the next start">{modeName(kept, status.default)}</Row>{/if}
		</dl>
	{/if}
	{#if current}<Muted>{modeHint(current)}</Muted>{/if}
	<div class="flex flex-wrap gap-2">
		<RestartButton label="Restart" title="Restart the node?" onconfirm={onrestart}>
			Apps stop, and the console is away for about a minute.
		</RestartButton>
		<ShutdownButton onconfirm={onshutdown} />
		{#if status}
			<Button
				variant="outline"
				onclick={() => {
					chosen = String(status.current ?? status.default ?? "")
					asking = true
				}}
			>
				Change power mode
			</Button>
		{/if}
	</div>
	<FormDialog
		bind:open={asking}
		title="Change the power mode?"
		description="It changes at once, and stays."
		submit="Change it"
		action={async (form) => {
			r.set(
				await api<PowerStatus>("/api/v1/power-mode", {
					method: "PUT",
					body: {
						mode: Number(field(form, "mode")),
						supply_checked: field(form, "supply_checked") !== "",
					},
				}),
			)
			asking = false
		}}
	>
		{#if status}
			<Picker
				name="mode"
				label="Power mode"
				items={[...status.modes].sort(byPower).map((mode) => ({
					value: String(mode.id),
					label: modeName(mode, status.default),
					detail: modeHint(mode),
				}))}
				value={chosen ?? ""}
				onchange={(value) => (chosen = value)}
			/>
		{/if}
		{#if pick?.name === "MAXN"}
			<Notice level="warn" title="Maximum needs a supply of 15 V or more">
				<div class="grid gap-2">
					<p>On a 12 V supply the node can reset under load. It can't measure its own supply.</p>
					<Label class="items-center gap-3 leading-snug">
						<Checkbox name="supply_checked" required />
						This node's supply gives 15 V or more
					</Label>
				</div>
			</Notice>
		{/if}
	</FormDialog>
</Panel>
