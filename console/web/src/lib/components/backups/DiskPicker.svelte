<!-- The disks plugged into the node that backups could go on, and a way to format one that can't take them yet. Asked
     for when the form opens; the node's backup-disks event keeps the list current while it's open. -->
<script lang="ts">
	import RefreshCw from "@lucide/svelte/icons/refresh-cw"
	import { onMount } from "svelte"
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { type Disk, diskName } from "#lib/backups.ts"
	import { api } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { field } from "#lib/state/work.svelte.ts"

	let { chosen }: { chosen?: string } = $props()
	const disks = resource<{ disks: Disk[] }>("/api/v1/backups/disks")
	// svelte-ignore state_referenced_locally
	let selected = $state(chosen ?? "")
	let formatting = $state<Disk | null>(null)
	onMount(() => void disks.refresh())

	const list = $derived(disks.data?.disks ?? null)
	const usable = $derived(
		(list ?? []).flatMap((d) => (d.filesystems ?? []).filter((f) => f.usable).map((f) => ({ d, f }))),
	)
	const current = $derived(usable.find((u) => u.f.id === selected))
	const unusable = $derived((list ?? []).filter((d) => !(d.filesystems ?? []).some((f) => f.usable)))
</script>

<div class="grid gap-3">
	<ErrorNote error={disks.error} />
	{#if !list && !disks.error}<Spinner />{/if}
	{#if list && list.length === 0}<Muted>No disk is plugged in.</Muted>{/if}
	{#if usable.length > 0}
		<Choice
			name="disk"
			label="Disk"
			value={selected}
			options={usable.map(({ d, f }) => ({
				value: f.id,
				label: diskName(d, f),
				hint: [f.type, d.transport].filter(Boolean).join(", "),
			}))}
			onchange={(value) => (selected = value)}
		/>
	{/if}
	<input type="hidden" name="disk_name" value={current ? diskName(current.d, current.f) : ""} />
	{#each unusable as d (d.device)}
		<div class="flex items-center justify-between gap-3 rounded-lg border p-3 text-sm">
			<span class="grid gap-0.5">
				<span class="font-medium">{diskName(d)}</span>
				<span class="text-muted-foreground">{(d.filesystems ?? [])[0]?.why ?? "No filesystem."}</span>
			</span>
			<Button type="button" variant="outline" size="sm" onclick={() => (formatting = d)}>Format</Button>
		</div>
	{/each}
	<Button type="button" variant="ghost" size="sm" class="justify-self-start" onclick={() => void disks.refresh()}>
		<RefreshCw aria-hidden="true" />
		Look again
	</Button>
	<FormDialog
		bind:open={() => formatting !== null, (open) => !open && (formatting = null)}
		title="Erase {formatting ? diskName(formatting) : ''}?"
		description="Everything on it is lost. It's made a disk for backups."
		submit="Erase and format"
		destructive
		action={async (form) => {
			const made = await api<{ id: string }>("/api/v1/backups/disks/format", {
				method: "POST",
				timeoutMs: 1_800_000,
				body: { device: formatting?.device, current_password: field(form, "current_password") },
			})
			formatting = null
			await disks.refresh()
			selected = made.id
		}}
	>
		<CurrentPassword />
	</FormDialog>
</div>
