<!-- Power mode: the modes, lowest power first, with the one in use ticked. Choosing one changes it at once, for good, even the
     one in use where another is kept for the next start.
     Maximum needs a stronger supply than the node can check for itself, so it asks. -->
<script lang="ts">
	import Check from "@lucide/svelte/icons/check"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { rowOpens } from "#lib/components/list/box.ts"
	import List from "#lib/components/list/List.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { Submit } from "#lib/state/work.svelte.ts"
	import { byPower, modeHint, modeName } from "#lib/system.ts"
	import type { PowerModeInfo, PowerStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const MAXIMUM = "MAXN"

	const r = resource<PowerStatus>("/api/v1/power-mode")
	const status = $derived(r.data)
	const modes = $derived([...(status?.modes ?? [])].sort(byPower))
	const kept = $derived(status?.modes.find((mode) => mode.id === status.saved && mode.id !== status.current))
	let asking = $state(false)
	let changing = $state<number | null>(null)
	const change = new Submit(async () => {})

	const put = async (mode: PowerModeInfo, supply_checked: boolean) =>
		r.set(await api<PowerStatus>("/api/v1/power-mode", { method: "PUT", body: { mode: mode.id, supply_checked } }))

	function choose(mode: PowerModeInfo) {
		if ((mode.id === status?.current && !kept) || change.busy) return
		if (mode.name === MAXIMUM) {
			asking = true
			return
		}
		changing = mode.id
		void change.run(() => put(mode, false)).finally(() => (changing = null))
	}
</script>

<PageHead title="Power mode" />
<ErrorNote error={r.error ?? change.error} />
{#if status}
	<List>
		<div role="group" aria-label="Power mode">
			{#each modes as mode (mode.id)}
				{@const on = mode.id === status.current}
				<button
					type="button"
					aria-pressed={on}
					class={cn(rowOpens, "grid min-h-14 w-full grid-cols-[minmax(0,1fr)_1.25rem] items-center gap-3 border-t px-4 py-2 text-left first:border-t-0")}
					onclick={() => choose(mode)}
				>
					<span class="grid">
						<span>{modeName(mode, status.default)}</span>
						<span class="text-xs text-muted-foreground">{modeHint(mode)}</span>
					</span>
					{#if changing === mode.id}<Spinner class="size-5" />{:else if on}<Check aria-hidden="true" class="size-5" />{/if}
				</button>
			{/each}
		</div>
	</List>
	{#if kept}<Note>{modeName(kept, status.default)} from the next start.</Note>{/if}
{/if}

<FormDialog
	bind:open={asking}
	title="Use Maximum?"
	description="On a 12 V supply the node can restart under load."
	submit="Use it"
	action={async () => {
		const maximum = modes.find((mode) => mode.name === MAXIMUM)
		if (maximum) await put(maximum, true)
		asking = false
	}}
>
	<Label class="min-h-11 items-center gap-3 leading-snug font-normal">
		<Checkbox name="supply_checked" required />
		Its supply gives 15 V or more
	</Label>
</FormDialog>
