<!-- Rows with a filter, menus of each faceted column's values, sorting, a choice of columns and pages. With only a few
     rows it has none of that, but the choice of columns where one is hidden. Where the table is narrow, as on a phone, each row folds to its name and one quiet line of
     the rest, with its actions at the right: the same cells, laid out by the styles below. -->
<script lang="ts" generics="T">
	import ArrowDown from "@lucide/svelte/icons/arrow-down"
	import ArrowUpDown from "@lucide/svelte/icons/arrow-up-down"
	import ArrowUp from "@lucide/svelte/icons/arrow-up"
	import ChevronLeft from "@lucide/svelte/icons/chevron-left"
	import ChevronRight from "@lucide/svelte/icons/chevron-right"
	import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down"
	import Columns3 from "@lucide/svelte/icons/columns-3"
	import Search from "@lucide/svelte/icons/search"
	import X from "@lucide/svelte/icons/x"
	import type { Snippet } from "svelte"
	import { box } from "#lib/components/list/box.ts"
	import Empty from "#lib/components/list/Empty.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { cn } from "#lib/utils.ts"
	import Facet from "./Facet.svelte"
	import { compare, FEW_ROWS, foldedAs, storeColumns, storedColumns, type Column, type Sort } from "./table.ts"

	let {
		id,
		label,
		data,
		columns,
		rowId,
		empty,
		sort = null,
		filters = {},
		pageSize = 25,
		more,
	}: {
		/** Names the table, to keep each viewer's choice of columns. */
		id: string
		/** The table's accessible name. */
		label: string
		data: T[]
		columns: Column<T>[]
		rowId: (row: T) => string
		/** Shown instead of the table when it has no rows at all. */
		empty: string
		sort?: Sort | null
		/** Facets chosen to begin with, by column. */
		filters?: Record<string, string[]>
		pageSize?: number
		/** Beside the row count, such as a button that loads older rows. */
		more?: Snippet
	} = $props()

	const key = $derived(`patai.columns.${id}`)
	let visibility = $state<Record<string, boolean>>({})
	$effect.pre(() => {
		visibility = { ...Object.fromEntries(columns.filter((c) => c.hidden).map((c) => [c.id, false])), ...storedColumns(key) }
	})
	let query = $state("")
	// svelte-ignore state_referenced_locally
	let chosen = $state<Record<string, string[]>>({ ...filters })
	// svelte-ignore state_referenced_locally
	let sorting = $state<Sort | null>(sort)
	let page = $state(0)

	const shownColumns = $derived(columns.filter((c) => visibility[c.id] !== false))
	const text = (v: unknown) => (v === null || v === undefined ? "" : String(v))
	const filtered = $derived.by(() => {
		const words = query.trim().toLowerCase()
		return data.filter((row) => {
			for (const [column, values] of Object.entries(chosen)) {
				const c = columns.find((item) => item.id === column)
				if (c?.value && values.length > 0 && !values.includes(text(c.value(row)))) return false
			}
			if (!words) return true
			return columns.some((c) => c.value && c.searchable !== false && text(c.value(row)).toLowerCase().includes(words))
		})
	})
	const sorted = $derived.by(() => {
		const c = sorting && columns.find((item) => item.id === sorting!.id)
		const read = c ? (c.sortBy ?? c.value) : undefined
		if (!read) return filtered
		const out = [...filtered].sort((a, b) => compare(read(a), read(b)))
		return sorting!.desc ? out.reverse() : out
	})
	const pages = $derived(Math.max(1, Math.ceil(sorted.length / pageSize)))
	$effect.pre(() => {
		if (page > 0 && page >= pages) page = pages - 1
	})
	const rows = $derived(sorted.slice(page * pageSize, (page + 1) * pageSize))
	const isFiltered = $derived(Boolean(query.trim()) || Object.values(chosen).some((v) => v.length > 0))
	const few = $derived(data.length < FEW_ROWS && !isFiltered && !more)
	const titleId = $derived(shownColumns.find((c) => c.title)?.id ?? shownColumns[0]?.id)
	const facets = $derived(shownColumns.filter((c) => c.facet && c.value))
	// A row's first column names it, and its actions are how it's changed: neither can be hidden.
	const hideable = $derived(columns.filter((c, index) => index > 0 && !c.actions))

	// A short table has no toolbar, but what it leaves out has to be reachable.
	// One hidden to begin with keeps the menu, or showing it would take the menu away.
	const someHidden = $derived(hideable.some((c) => c.hidden || visibility[c.id] === false))

	function toggleSort(c: Column<T>) {
		// A sorted column turns round on a click, rather than going back to the order rows came in.
		sorting = sorting?.id === c.id ? { id: c.id, desc: !sorting.desc } : { id: c.id, desc: false }
		page = 0
	}
	function setVisible(column: string, on: boolean) {
		visibility = { ...visibility, [column]: on }
		storeColumns(key, visibility)
	}
	const canSort = (c: Column<T>) => !c.actions && Boolean(c.sortBy ?? c.value) && c.sortable !== false
</script>

{#snippet columnsMenu()}
	<DropdownMenu.Root>
		<DropdownMenu.Trigger>
			{#snippet child({ props })}
				<Button {...props} size="sm" variant="outline">
					<Columns3 aria-hidden="true" />
					Columns
				</Button>
			{/snippet}
		</DropdownMenu.Trigger>
		<DropdownMenu.Content align="end" class="w-auto min-w-44">
			<DropdownMenu.Group>
				<DropdownMenu.Label>Show</DropdownMenu.Label>
				{#each hideable as c (c.id)}
					<DropdownMenu.CheckboxItem
						checked={visibility[c.id] !== false}
						onCheckedChange={(on) => setVisible(c.id, on)}
						closeOnSelect={false}
					>
						{c.header}
					</DropdownMenu.CheckboxItem>
				{/each}
			</DropdownMenu.Group>
		</DropdownMenu.Content>
	</DropdownMenu.Root>
{/snippet}

{#if data.length === 0}
	<Empty title={empty} />
	{@render more?.()}
{:else}
	<div class="folds grid min-w-0 gap-3">
		{#if !few}
			<div class="flex flex-wrap items-center gap-2">
				<div class="relative w-full sm:w-56">
					<Search
						aria-hidden="true"
						class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
					/>
					<Input
						type="search"
						aria-label="Filter {label.toLowerCase()}"
						placeholder="Filter"
						bind:value={query}
						oninput={() => (page = 0)}
						class="h-9 pl-8"
					/>
				</div>
				{#each facets as c (c.id)}
					<Facet
						title={c.header}
						values={data.map((row) => text(c.value!(row)))}
						label={c.facet?.label}
						bind:chosen={() => chosen[c.id] ?? [], (next) => ((chosen = { ...chosen, [c.id]: next }), (page = 0))}
					/>
				{/each}
				{#if isFiltered}
					<Button
						size="sm"
						variant="ghost"
						onclick={() => {
							// Every filter off, those it began with too.
							chosen = {}
							query = ""
							page = 0
						}}
					>
						<X aria-hidden="true" />
						Reset
					</Button>
				{/if}
				<span class="ml-auto flex gap-2">
					<!-- Folded, it has no headers to press. -->
					<span class="sort">
						<DropdownMenu.Root>
							<DropdownMenu.Trigger>
								{#snippet child({ props })}
									<Button {...props} size="sm" variant="outline">
										<ArrowUpDown aria-hidden="true" />
										Sort
									</Button>
								{/snippet}
							</DropdownMenu.Trigger>
							<DropdownMenu.Content align="end" class="w-auto min-w-44">
								{#each shownColumns.filter(canSort) as c (c.id)}
									<DropdownMenu.Item onSelect={() => toggleSort(c)}>
										{c.header}
										{#if sorting?.id === c.id}
											<span class="sr-only">{sorting.desc ? "descending" : "ascending"}</span>
											{#if sorting.desc}<ArrowDown aria-hidden="true" class="ml-auto" />{:else}<ArrowUp aria-hidden="true" class="ml-auto" />{/if}
										{/if}
									</DropdownMenu.Item>
								{/each}
							</DropdownMenu.Content>
						</DropdownMenu.Root>
					</span>
					{#if hideable.length > 0}{@render columnsMenu()}{/if}
				</span>
			</div>
		{:else if someHidden}
			<div class="flex justify-end">{@render columnsMenu()}</div>
		{/if}

		<div class={cn(box, "table-box")}>
			<!-- Folded, these aren't laid out as a table any more, and a browser would stop calling them one: hence the roles. -->
			<!-- svelte-ignore a11y_no_redundant_roles -->
			<table role="table" aria-label={label} class="w-full text-sm">
				<thead role="rowgroup">
					<tr role="row">
						{#each shownColumns as c (c.id)}
							{@const on = sorting?.id === c.id ? (sorting.desc ? "desc" : "asc") : null}
							<th
								role="columnheader"
								scope="col"
								aria-label={c.actions ? "Actions" : c.header}
								aria-sort={on === "asc" ? "ascending" : on === "desc" ? "descending" : undefined}
								class={cn(
									"h-10 px-2 text-left text-xs font-medium whitespace-nowrap text-muted-foreground first:pl-4 last:pr-4",
									c.numeric && "text-right",
								)}
							>
								{#if c.actions}
									<!-- Named, with nothing to show. -->
								{:else if canSort(c) && !few}
									<button
										type="button"
										onclick={() => toggleSort(c)}
										class={cn(
											"relative -mx-2 inline-flex h-8 items-center gap-1 rounded-md px-2 outline-none after:absolute after:inset-x-0 after:-inset-y-1.5 hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50",
											c.numeric && "flex-row-reverse",
											on && "text-foreground",
										)}
									>
										{#if c.headerCell}{@render c.headerCell()}{:else}{c.header}{/if}
										{#if on === "asc"}<ArrowUp aria-hidden="true" class="size-3.5" />
										{:else if on === "desc"}<ArrowDown aria-hidden="true" class="size-3.5" />
										{:else}<ChevronsUpDown aria-hidden="true" class="size-3.5 opacity-40" />{/if}
									</button>
								{:else if c.headerCell}
									{@render c.headerCell()}
								{:else}
									{c.header}
								{/if}
							</th>
						{/each}
					</tr>
				</thead>
				<tbody role="rowgroup">
					{#each rows as row (rowId(row))}
						<tr role="row" data-actions={shownColumns.some((c) => c.actions) || undefined}>
							{#each shownColumns as c (c.id)}
								{@const value = text(c.value?.(row))}
								<td
									role="cell"
									data-cell={foldedAs(c, titleId, row)}
									data-lead={c.lead}
									class={cn(
										"h-12 border-t px-2 py-1.5 whitespace-nowrap first:pl-4 last:pr-4",
										c.numeric && "text-right tabular-nums",
										// Never off the side of a table wider than the page.
										c.actions && "sticky right-0 w-px bg-card",
										c.class,
									)}
								>
									{#if c.cell}{@render c.cell(row)}{:else}{value}{/if}
								</td>
							{/each}
						</tr>
					{/each}
					{#if sorted.length === 0}
						<tr role="row"><td role="cell" data-cell="title" colspan={shownColumns.length} class="h-16 border-t text-center text-muted-foreground">No matches.</td></tr>
					{/if}
				</tbody>
			</table>
		</div>

		{#if !few}
			<div class="flex flex-wrap items-center gap-x-3 gap-y-2 px-1 text-sm text-muted-foreground">
				<span class="tabular-nums">
					{isFiltered ? `${sorted.length.toLocaleString()} of ${data.length.toLocaleString()}` : data.length.toLocaleString()}
					{(isFiltered ? data.length : sorted.length) === 1 ? "row" : "rows"}
				</span>
				{@render more?.()}
				{#if pages > 1}
					<div class="ml-auto flex items-center gap-1">
						<span class="mr-2 tabular-nums">Page {page + 1} of {pages}</span>
						<Button size="icon-sm" variant="outline" aria-label="Previous page" disabled={page === 0} onclick={() => page--}>
							<ChevronLeft aria-hidden="true" />
						</Button>
						<Button
							size="icon-sm"
							variant="outline"
							aria-label="Next page"
							disabled={page >= pages - 1}
							onclick={() => page++}
						>
							<ChevronRight aria-hidden="true" />
						</Button>
					</div>
				{/if}
			</div>
		{/if}
	</div>
{/if}

<style>
	/* The folded row. Outside Tailwind's layers, so it wins over a cell's own classes. */
	.folds {
		container-type: inline-size;
	}
	.table-box {
		overflow-x: auto;
	}
	.sort {
		display: none;
	}

	@container (width < 40rem) {
		table,
		tbody {
			display: block;
		}
		/* Its headers are still read out. */
		thead {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		/* Out of the keyboard's way, where it can't be seen. */
		thead button {
			visibility: hidden;
		}
		.sort {
			display: inline-flex;
		}
		tbody tr {
			position: relative;
			display: flex;
			flex-wrap: wrap;
			align-content: center;
			min-height: 3.5rem;
			padding: 0.5rem 1rem;
			border-top: 1px solid var(--border);
		}
		tbody tr:first-child {
			border-top: 0;
		}
		tr[data-actions] {
			padding-right: 4rem;
		}
		td {
			height: auto;
			padding: 0 !important;
			border: 0;
			min-width: 0;
		}
		[data-cell="title"] {
			order: -1;
			flex: 0 0 100%;
			white-space: normal;
			overflow-wrap: anywhere;
		}
		[data-cell="none"] {
			display: none;
		}
		[data-cell="more"] {
			max-width: 100%;
			text-align: left;
			font-size: 0.75rem;
			font-weight: 400;
			color: var(--muted-foreground);
			white-space: normal;
			overflow-wrap: anywhere;
		}
		[data-cell="more"][data-lead]::before {
			content: attr(data-lead) " ";
		}
		/* A line that wraps ends with its dot rather than starting with it. */
		[data-cell="more"]:has(~ [data-cell="more"])::after {
			content: "\00a0·\00a0";
			font-family: var(--font-sans);
		}
		[data-cell="actions"] {
			position: absolute;
			top: 50%;
			right: 0.75rem;
			width: auto;
			background: none;
			translate: 0 -50%;
		}
	}
</style>
