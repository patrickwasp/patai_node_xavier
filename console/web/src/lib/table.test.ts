import assert from "node:assert/strict"
import { test } from "node:test"

import { type Column, compare, foldedAs } from "./components/table/table.ts"

type Row = { name: string; role: string; result: string }
const columns: Column<Row>[] = [
	{ id: "name", header: "Name", value: (row) => row.name },
	{ id: "role", header: "Role", value: (row) => row.role },
	{ id: "user", header: "Username", value: (row) => row.name, folded: false },
	{ id: "result", header: "Result", value: (row) => row.result, folded: (row) => row.result !== "Ok" },
	{ id: "actions", header: "Actions", actions: true },
]
const folded = (row: Row) => columns.map((column) => foldedAs(column, "name", row))

test("a folded row: its name, what else there is to say, and its actions", () => {
	assert.deepEqual(folded({ name: "Ada", role: "Owner", result: "Ok" }), ["title", "more", "none", "none", "actions"])
	assert.deepEqual(folded({ name: "Ada", role: "", result: "Refused" }), ["title", "none", "none", "more", "actions"])
})

test("sorting: numbers as numbers, text as people read it, empty last", () => {
	assert.deepEqual(["b", "", "a10", "a2"].sort(compare), ["a2", "a10", "b", ""])
	assert.deepEqual([10, null, 9, 0].sort(compare), [0, 9, 10, null])
})
