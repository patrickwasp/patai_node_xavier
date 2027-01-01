<!-- Who did what on this node, newest first. An owner's. The first 50 come with the page; Load older asks for the next. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Badge } from "#lib/components/ui/badge/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { capitalise, when } from "#lib/format.ts"
	import { actorLabel, appTitle, auditAction, auditRefused, auditTarget, wayLabel } from "#lib/labels.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { AuditEntry } from "#lib/types.ts"
	import { AUDIT_FIRST, AUDIT_PAGE } from "./logs.ts"

	// The first page came with the page, as it is now (its +page.ts waited for it).
	const first = resource<AuditEntry[]>(AUDIT_FIRST)
	let entries = $state.raw<AuditEntry[] | null>(first.data ?? null)
	// The API's page size: a shorter page is the last one.
	let more = $state((first.data?.length ?? 0) === AUDIT_PAGE)
	let busy = $state(false)
	let error = $state<string | null>(null)

	async function loadOlder(before: number) {
		busy = true
		error = null
		try {
			const page = await api<AuditEntry[]>(`/api/v1/audit?limit=${AUDIT_PAGE}&before=${before}`)
			entries = [...(entries ?? []), ...page]
			more = page.length === AUDIT_PAGE
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}

	const actor = (entry: AuditEntry) => actorLabel(entry.actor, entry.actor_name)
	const result = (entry: AuditEntry) => capitalise(entry.result) + (entry.count > 1 ? ` ×${entry.count}` : "")

	const columns: Column<AuditEntry>[] = [
		{
			id: "seq",
			header: "#",
			value: (entry) => entry.seq,
			numeric: true,
			class: "font-mono text-xs text-muted-foreground",
			hidden: true,
		},
		// Sorted by the trail's order, which a wrong clock can't change.
		{
			id: "at",
			header: "When",
			value: (entry) => when(entry.at) ?? "No date",
			sortBy: (entry) => entry.seq,
			searchable: false,
			class: "text-xs text-muted-foreground",
		},
		{ id: "actor", header: "Who", value: actor, facet: {}, class: "font-medium" },
		{ id: "action", header: "What", value: (entry) => auditAction(entry.action, auditRefused(entry)), facet: {}, cell: actionCell, title: true, class: "whitespace-normal" },
		{ id: "person", header: "Whom", value: (entry) => entry.person_name ?? "", facet: {}, folded: (entry) => entry.person_name !== actor(entry) },
		{ id: "target", header: "On", value: auditTarget, cell: targetCell, class: "max-w-56 min-w-28 whitespace-normal wrap-anywhere" },
		{ id: "app", header: "App", value: (entry) => appTitle(entry.app), facet: {}, hidden: true },
		{ id: "device", header: "Device", value: (entry) => entry.device, facet: {}, hidden: true },
		{ id: "result", header: "Result", value: result, facet: {}, hidden: true },
		{
			id: "source",
			header: "From",
			value: (entry) => (entry.way ? `${entry.source} · ${wayLabel(entry.way)}` : entry.source),
			facet: {},
			class: "font-mono text-xs",
		},
		{
			id: "session",
			header: "Session",
			value: (entry) => entry.session,
			class: "font-mono text-xs text-muted-foreground",
			hidden: true,
		},
		{
			id: "boot",
			header: "Start",
			value: (entry) => entry.boot_id.trim().slice(0, 8),
			facet: {},
			class: "font-mono text-xs text-muted-foreground",
			hidden: true,
		},
	]
</script>

{#snippet actionCell(entry: AuditEntry)}
	{auditAction(entry.action, auditRefused(entry))}{#if entry.count > 1}{" "}×{entry.count}{/if}
	{#if auditRefused(entry)}<Badge variant="destructive" class="ml-1">{capitalise(entry.result)}</Badge>{/if}
{/snippet}

<!-- A name as the node has it, or words. -->
{#snippet targetCell(entry: AuditEntry)}
	<span class={entry.kind === "account" ? undefined : "font-mono text-xs"}>{auditTarget(entry)}</span>
{/snippet}

{#snippet loadMore()}
	<Button
		size="sm"
		variant="outline"
		disabled={busy}
		onclick={() => {
			const last = entries?.[entries.length - 1]
			if (last) void loadOlder(last.seq)
		}}
	>
		{busy ? "Loading…" : "Load older"}
	</Button>
{/snippet}

<ErrorNote error={error ?? (entries === null ? first.error : null)} />
{#if entries}
	<DataTable
		id="audit"
		label="Audit trail"
		data={entries}
		{columns}
		rowId={(entry) => String(entry.seq)}
		empty="Nothing yet"
		sort={{ id: "at", desc: true }}
		pageSize={50}
		more={more ? loadMore : undefined}
	/>
	<Note>Sign-ins are kept 90 days.</Note>
{/if}
