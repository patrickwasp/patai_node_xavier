<!-- Rows with a filter, menus of each faceted column's values, sorting, a choice of columns and pages. -->
<script lang="ts" generics="T">
	import ArrowDown from "@lucide/svelte/icons/arrow-down"
	import ArrowUp from "@lucide/svelte/icons/arrow-up"
	import ChevronLeft from "@lucide/svelte/icons/chevron-left"
	import ChevronRight from "@lucide/svelte/icons/chevron-right"
	import ChevronsUpDown from "@lucide/svelte/icons/chevrons-up-down"
	import Columns3 from "@lucide/svelte/icons/columns-3"
	import Search from "@lucide/svelte/icons/search"
	import X from "@lucide/svelte/icons/x"
	import type { Snippet } from "svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import * as Table from "#lib/components/ui/table/index.ts"
	import { cn } from "#lib/utils.ts"
	import Facet from "./Facet.svelte"
	import { compare, storeColumns, storedColumns, type Column, type Sort } from "./table.ts"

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
		empty: string | Snippet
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
	const facets = $derived(shownColumns.filter((c) => c.facet && c.value))
	// A row's first column names it, and its actions are how it's changed: neither can be hidden.
	const hideable = $derived(columns.filter((c, index) => index > 0 && !c.actions))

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

{#if data.length === 0}
	<div class="flex flex-wrap items-center gap-3">
		<Muted>{#if typeof empty === "string"}{empty}{:else}{@render empty()}{/if}</Muted>
		{@render more?.()}
	</div>
{:else}
	<div class="grid min-w-0 gap-3">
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
			{#if hideable.length > 0}
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Button {...props} size="sm" variant="outline" class="ml-auto">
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
			{/if}
		</div>

		<Table.Root aria-label={label}>
			<Table.Header>
				<Table.Row class="hover:bg-transparent">
					{#each shownColumns as c (c.id)}
						{@const on = sorting?.id === c.id ? (sorting.desc ? "desc" : "asc") : null}
						<Table.Head
							aria-sort={on === "asc" ? "ascending" : on === "desc" ? "descending" : undefined}
							class={cn(c.numeric && "text-right")}
						>
							{#if c.actions}
								<span class="sr-only">Actions</span>
							{:else if canSort(c)}
								<button
									type="button"
									onclick={() => toggleSort(c)}
									class={cn(
										"-mx-2 inline-flex h-8 items-center gap-1 rounded-md px-2 outline-none hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50",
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
						</Table.Head>
					{/each}
				</Table.Row>
			</Table.Header>
			<Table.Body>
				{#each rows as row (rowId(row))}
					<Table.Row>
						{#each shownColumns as c (c.id)}
							<Table.Cell class={cn(c.numeric && "text-right tabular-nums", c.class)}>
								{#if c.cell}{@render c.cell(row)}{:else}{text(c.value?.(row))}{/if}
							</Table.Cell>
						{/each}
					</Table.Row>
				{/each}
				{#if sorted.length === 0}
					<Table.Row class="hover:bg-transparent">
						<Table.Cell colspan={shownColumns.length} class="h-16 text-center text-muted-foreground">No matches.</Table.Cell>
					</Table.Row>
				{/if}
			</Table.Body>
		</Table.Root>

		<div class="flex flex-wrap items-center gap-x-3 gap-y-2 text-sm text-muted-foreground">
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
	</div>
{/if}
