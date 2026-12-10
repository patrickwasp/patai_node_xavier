// A table's columns (DataTable.svelte). Each says how to read its value from a row, which sorting, filtering and a
// facet's menu use, and how to show it, a snippet or the value as text.
import type { Snippet } from "svelte"

export type Value = string | number | boolean | null | undefined

export type Column<T> = {
	id: string
	/** Its header, and its name in the Columns menu. */
	header: string
	/** How its header shows, such as with a tooltip, where it isn't just the words. */
	headerCell?: Snippet
	/** What it holds, for sorting, the filter and its facet. Without one, it can't sort. */
	value?: (row: T) => Value
	/** What it sorts by, where that isn't its value: a date shown in words, a trail by its order. */
	sortBy?: (row: T) => Value
	/** How a cell shows. Without one, the value as text. */
	cell?: Snippet<[T]>
	/** It sorts by its value: true by default when it has one. */
	sortable?: boolean
	/** The filter box looks in its value: true by default. False for dates, numbers and values only there to sort. */
	searchable?: boolean
	/** A number: right-aligned, in tabular figures. */
	numeric?: boolean
	/** Filtered from a menu of its values. label puts a value in words. */
	facet?: { label?: (value: string) => string }
	/** Classes for its cells, such as letting long text wrap. */
	class?: string
	/** Hidden until a viewer shows it. */
	hidden?: boolean
	/** Row actions: never hidden, never sorted, a sr-only header. */
	actions?: boolean
}

export type Sort = { id: string; desc: boolean }

/** Sorts by a column's value: numbers as numbers, text as people read it, empty last either way. */
export function compare(a: Value, b: Value): number {
	const empty = (v: Value) => v === null || v === undefined || v === ""
	if (empty(a) || empty(b)) return empty(a) === empty(b) ? 0 : empty(a) ? 1 : -1
	if (typeof a === "number" && typeof b === "number") return a - b
	if (typeof a === "boolean" && typeof b === "boolean") return Number(a) - Number(b)
	return String(a).localeCompare(String(b), undefined, { numeric: true, sensitivity: "base" })
}

/** What a viewer has hidden of a table's columns, kept in this browser only. */
export function storedColumns(key: string): Record<string, boolean> {
	try {
		const value = JSON.parse(localStorage.getItem(key) ?? "{}")
		return value && typeof value === "object" ? value : {}
	} catch {
		return {}
	}
}

export function storeColumns(key: string, visibility: Record<string, boolean>) {
	try {
		localStorage.setItem(key, JSON.stringify(visibility))
	} catch {
		// A private window, or storage off: the choice lasts this page.
	}
}
