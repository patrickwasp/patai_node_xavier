<!-- An app's requests, a line each, newest first: never what was asked or answered. The newest page is a kept GET
     (/api/v1/api-requests?app={name}&limit=50), so a page that lists it in its _gets shows it at once; older pages come
     on asking. -->
<script lang="ts">
	import { untrack } from "svelte"
	import { modelTitle, STATUS } from "#lib/apps.ts"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import DataTable from "#lib/components/table/DataTable.svelte"
	import type { Column } from "#lib/components/table/table.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { capitalise, when } from "#lib/format.ts"
	import { queryEscape } from "#lib/routes.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { need, resource } from "#lib/state/cache.svelte.ts"
	import type { APIRequest, App, WorkloadStatus } from "#lib/types.ts"
	import { number, PARTS, seconds } from "#lib/usage.ts"
	import { cn } from "#lib/utils.ts"

	let { app }: { app: App } = $props()

	const PAGE = 50

	const path = $derived(`/api/v1/api-requests?app=${queryEscape(app.name)}&limit=${PAGE}`)
	const first = $derived(resource<APIRequest[]>(path))
	$effect(() => {
		const wanted = path
		untrack(() => void need(wanted))
	})
	/** Older pages, as they were asked for, after the newest. */
	let older = $state<{ path: string; lines: APIRequest[]; more: boolean } | null>(null)
	const tail = $derived(older?.path === path ? older : null)
	const lines = $derived(first.data ? [...first.data, ...(tail?.lines ?? [])] : null)
	const more = $derived(tail ? tail.more : first.data?.length === PAGE)
	let busy = $state(false)
	let error = $state<string | null>(null)

	/** The newest again. The page's head has the button. */
	export async function refresh() {
		busy = true
		await first.refresh()
		if (!first.error) {
			older = null
			error = null
		}
		busy = false
	}

	async function loadOlder() {
		const shown = lines
		if (!shown || shown.length === 0) return
		const from = path
		busy = true
		try {
			const page = await api<APIRequest[]>(`${from}&before=${shown[shown.length - 1].id}`)
			older = { path: from, lines: [...(tail?.lines ?? []), ...page], more: page.length === PAGE }
			error = null
		} catch (failure) {
			error = plainError(failure)
		} finally {
			busy = false
		}
	}

	const status = resource<WorkloadStatus>(STATUS)
	const titleOf = (name: string) => app.apis.find((item) => item.name === name)?.title ?? capitalise(name)
	const columns: Column<APIRequest>[] = [
		{
			id: "at",
			header: "Time",
			value: (line) => Date.parse(line.at),
			cell: atCell,
			searchable: false,
			class: "text-xs text-muted-foreground tabular-nums",
		},
		// The model says which it was.
		{ id: "api", header: "API", value: (line) => titleOf(line.api), facet: {}, hidden: true },
		{ id: "key", header: "From", value: (line) => (line.key === "" ? "A removed person" : line.key), facet: {}, class: "min-w-24 whitespace-normal wrap-anywhere" },
		{ id: "part", header: "Part", value: (line) => PARTS[line.part]?.[0] ?? line.part, facet: {}, hidden: true },
		{ id: "endpoint", header: "Endpoint", value: (line) => line.endpoint, class: "font-mono text-xs", hidden: true },
		{ id: "model", header: "Model", value: (line) => modelTitle(line.model, status.data), facet: {}, class: "min-w-28 whitespace-normal wrap-anywhere" },
		{ id: "status", header: "Status", value: (line) => line.status, cell: statusCell, facet: {}, numeric: true, lead: "Status" },
		{ id: "input_tokens", header: "Tokens in", value: (line) => line.input_tokens, cell: inCell, numeric: true, lead: "In" },
		{ id: "output_tokens", header: "Tokens out", value: (line) => line.output_tokens, cell: outCell, numeric: true, lead: "Out" },
		{ id: "images", header: "Images", value: (line) => line.images, cell: imagesCell, numeric: true, hidden: true },
		{ id: "millis", header: "Took", value: (line) => line.millis, cell: tookCell, numeric: true, searchable: false },
	]
</script>

{#snippet atCell(line: APIRequest)}{when(line.at, { seconds: true })}{/snippet}
{#snippet statusCell(line: APIRequest)}<span class={cn(line.status >= 400 && "text-destructive")}>{line.status}</span>{/snippet}
{#snippet inCell(line: APIRequest)}{number(line.input_tokens)}{/snippet}
{#snippet outCell(line: APIRequest)}{number(line.output_tokens)}{/snippet}
{#snippet imagesCell(line: APIRequest)}{number(line.images)}{/snippet}
{#snippet tookCell(line: APIRequest)}{seconds(line.millis)}{/snippet}

{#snippet loadMore()}
	<Button size="sm" variant="outline" disabled={busy} onclick={loadOlder}>Load older</Button>
{/snippet}

<ErrorNote error={error ?? first.error} />
{#if lines}
	<DataTable
		id="requests"
		label="Requests"
		data={lines}
		{columns}
		rowId={(line) => String(line.id)}
		empty="No requests yet"
		sort={{ id: "at", desc: true }}
		more={more ? loadMore : undefined}
	/>
{/if}
