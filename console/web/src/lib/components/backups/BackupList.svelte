<!-- The backups where they go, read from there (which can take a while, so it isn't part of the page's first data),
     each with Check and Restore. Read again when the place changes, a backup starts, or a new one is good. -->
<script lang="ts">
	import ArchiveRestore from "@lucide/svelte/icons/archive-restore"
	import FileCheck from "@lucide/svelte/icons/file-check"
	import RefreshCw from "@lucide/svelte/icons/refresh-cw"
	import { untrack } from "svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Badge } from "#lib/components/ui/badge/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import type { Backups, Listed } from "#lib/backups.ts"
	import { bytes, when } from "#lib/format.ts"
	import { api, plainError, startJob } from "#lib/state/api.ts"
	import { field, JobRun } from "#lib/state/work.svelte.ts"
	import type { Job } from "#lib/types.ts"
	import CheckNote from "./CheckNote.svelte"
	import KeyInput from "./KeyInput.svelte"
	import OptionalKey from "./OptionalKey.svelte"

	let {
		version,
		backups,
		onrestoring,
		onchecking,
	}: { version: number; backups: Backups; onrestoring: (job: Job) => void; onchecking: () => void } = $props()
	let list = $state.raw<Listed[] | null>(null)
	let error = $state<string | null>(null)
	// It starts reading at once, so the first paint says so.
	let loading = $state(true)
	let restoring = $state<Listed | null>(null)
	let checking = $state<Listed | null>(null)
	// The backup the last check was of, followed here from its start to its result.
	let checked = $state<Listed | null>(null)
	const check = new JobRun()
	$effect(() => () => check.dispose())

	async function load() {
		loading = true
		try {
			list = (await api<{ backups: Listed[] }>("/api/v1/backups/list", { timeoutMs: 90_000 })).backups
			error = null
		} catch (failure) {
			error = plainError(failure)
		} finally {
			loading = false
		}
	}
	const lastGood = $derived(backups.last_good)
	$effect(() => {
		void [version, lastGood]
		untrack(() => void load())
	})

	async function startCheck(form: FormData) {
		const target = checking
		if (!target) return
		const job = await startJob("/api/v1/backups/check", { name: target.name, secret: field(form, "secret") })
		checking = null
		checked = target
		void check.follow(job)
		onchecking()
	}

	async function restore(form: FormData) {
		const target = restoring
		if (!target) return
		const job = await startJob("/api/v1/backups/restore", {
			name: target.name,
			secret: field(form, "secret"),
			keep_identity: form.get("keep_identity") === "on",
			current_password: field(form, "current_password"),
		})
		restoring = null
		onrestoring(job)
	}

	const columns: Column<Listed>[] = [
		{ id: "created", header: "Made", value: (b) => b.created, cell: madeCell, searchable: false, class: "font-medium" },
		{ id: "unit", header: "From", value: (b) => b.unit ?? "", facet: {}, cell: fromCell },
		{ id: "size", header: "Size", value: (b) => b.size, numeric: true, cell: sizeCell },
		{ id: "key", header: "Key", value: (b) => b.key_id ?? "", facet: {}, class: "font-mono text-xs", cell: keyCell, lead: "Key" },
		{ id: "release", header: "Release", value: (b) => b.release ?? "", class: "text-muted-foreground", hidden: true },
		{ id: "actions", header: "Actions", cell: actionsCell, actions: true },
	]
</script>

{#snippet madeCell(b: Listed)}
	{when(b.created)}
{/snippet}

{#snippet fromCell(b: Listed)}
	<span class="flex items-center gap-2">
		{b.unit || "?"}
		{#if !b.this_unit && b.unit}<Badge variant="outline">Other</Badge>{/if}
	</span>
{/snippet}

{#snippet sizeCell(b: Listed)}
	{bytes(b.size)}
{/snippet}

{#snippet keyCell(b: Listed)}
	<span class={b.this_key ? "" : "text-muted-foreground"}>{b.key_id || "?"}</span>
{/snippet}

{#snippet actionsCell(b: Listed)}
	<RowActions label="Actions for the backup of {when(b.created) ?? ''}">
		<DropdownMenu.Item disabled={check.busy} onSelect={() => (checking = b)}>
			<FileCheck aria-hidden="true" />
			Check
		</DropdownMenu.Item>
		<DropdownMenu.Item onSelect={() => (restoring = b)}>
			<ArchiveRestore aria-hidden="true" />
			Restore
		</DropdownMenu.Item>
	</RowActions>
{/snippet}

{#snippet refresh()}
	<Button size="sm" variant="ghost" class="-mr-2 -mb-1.5" disabled={loading} onclick={() => void load()}>
		<RefreshCw aria-hidden="true" />
		Refresh
	</Button>
{/snippet}

<Section id="restore" title="Backups" action={refresh}>
	<ErrorNote {error} />
	{#if checked}
		<CheckNote of={checked} job={check.job} busy={check.busy} error={check.error} running={backups.running} />
	{/if}
	{#if list === null && loading}<Empty title="Reading them from where they go" />{/if}
	{#if list}
		<DataTable
			id="backups"
			label="Backups"
			data={list}
			{columns}
			rowId={(b) => b.name}
			empty="No backups yet"
			sort={{ id: "created", desc: true }}
		/>
	{/if}
	<FormDialog
		bind:open={() => checking !== null, (open) => !open && (checking = null)}
		title="Check this backup"
		description="Read back and checked against its record. With the key, opened and checked file by file."
		submit="Check"
		action={startCheck}
	>
		<OptionalKey />
	</FormDialog>
	<FormDialog
		bind:open={() => restoring !== null, (open) => !open && (restoring = null)}
		title="Restore this backup?"
		description={`Everything on this node is replaced with the backup of ${when(restoring?.created) ?? ""}, then it restarts. People sign in with the passwords they had then.`}
		submit="Restore"
		destructive
		action={restore}
	>
		<KeyInput />
		<Label class="items-start gap-3 font-normal leading-snug">
			<Checkbox name="keep_identity" class="mt-0.5" />
			<span class="grid gap-0.5">
				<span>The node it came from is still running</span>
				<span class="text-muted-foreground">Keeps this node's name, network settings, certificate and SSH host keys.</span>
			</span>
		</Label>
		<CurrentPassword />
	</FormDialog>
</Section>
