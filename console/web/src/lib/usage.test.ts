import assert from "node:assert/strict"
import { test } from "node:test"

import type { UsageAnswer, UsageRow } from "./types.ts"
import {
	chartOf,
	compact,
	DEFAULT_VIEW,
	dollars,
	groupBy,
	peopleByApp,
	readView,
	splitBy,
	sum,
	totalsGrid,
	viewHref,
	whoOf,
} from "./usage.ts"

const row = (fields: Partial<UsageRow>): UsageRow => ({
	requests: 0,
	errors: 0,
	input_tokens: 0,
	cached_tokens: 0,
	output_tokens: 0,
	images: 0,
	model_ms: 0,
	cost_usd: 0,
	cost_unknown: 0,
	...fields,
})

test("a count is three figures", () => {
	assert.equal(compact(950), "950")
	assert.equal(compact(12_345), "12.3 k")
	assert.equal(compact(4_560_000), "4.56 M")
})

test("a cost is rough, and says when some has no price", () => {
	assert.equal(dollars(row({})), "")
	assert.equal(dollars(row({ cost_unknown: 2 })), "—")
	assert.equal(dollars(row({ cost_usd: 0.004 })), "< US$0.01")
	assert.equal(dollars(row({ cost_usd: 1.234, cost_unknown: 1 })), "≈ US$1.23+")
})

test("rows add up, and groups come busiest first", () => {
	const rows = [
		row({ app: "chat", requests: 1, input_tokens: 10 }),
		row({ app: "ai-api", requests: 2, input_tokens: 500 }),
		row({ app: "chat", requests: 3, output_tokens: 20 }),
	]
	assert.equal(sum(rows).requests, 6)
	assert.deepEqual(
		groupBy(rows, (r) => r.app ?? "").map((g) => [g.key, g.total.requests]),
		[
			["ai-api", 2],
			["chat", 4],
		],
	)
})

test("who is named as they are now", () => {
	assert.deepEqual(whoOf({ kind: "app", name: "Chat", ref: "app" }), { name: "Chat itself", sub: "Work for nobody" })
	assert.deepEqual(whoOf({ kind: "key", name: "laptop", made_by: "Ana", deleted: true, ref: "key:1" }), {
		name: "laptop",
		sub: "Deleted key · made by Ana",
	})
	assert.deepEqual(whoOf({ kind: "person", id: "p1", name: "Ana", ref: "p1" }, new Map([["p1", "Owner · you"]])), {
		name: "Ana",
		sub: "Owner · you",
	})
})

test("a view comes from the address, and goes back without what's as it starts", () => {
	assert.deepEqual(readView(new URLSearchParams("")), DEFAULT_VIEW)
	assert.deepEqual(readView(new URLSearchParams("period=12m&tab=nope")), { ...DEFAULT_VIEW, period: "12m" })
	const url = new URL("https://node.local/usage/view/?app=chat&period=7")
	assert.equal(viewHref(url, { ...DEFAULT_VIEW, split: "who" }), "/usage/view/?app=chat&split=who")
	assert.equal(viewHref(new URL("https://node.local/usage/?tab=who"), DEFAULT_VIEW), "/usage/")
})

test("a chart has every day, the three biggest on their own and the rest as Others", () => {
	const answer: UsageAnswer = {
		zone: "UTC",
		from: "2026-12-07",
		to: "2026-12-09",
		outside: false,
		total: row({}),
		rows: ["a", "b", "c", "d", "e"].map((app, i) => row({ day: "2026-12-08", app, input_tokens: 100 - i })),
	}
	const chart = chartOf(answer, false, splitBy("app"))
	assert.equal(chart.buckets.length, 3)
	assert.ok(chart.buckets[2].long.endsWith(", so far"))
	assert.deepEqual(
		chart.series.map((s) => s.key),
		["a", "b", "c", "others"],
	)
	assert.deepEqual(chart.values[1], [100, 99, 98, 97 + 96])
	assert.deepEqual(chart.values[0], [0, 0, 0, 0])
})

test("the totals fill their row, whatever their number: no empty columns on a desktop", () => {
	assert.equal(totalsGrid(2).grid, "grid-cols-2")
	assert.equal(totalsGrid(3).grid, "grid-cols-2 md:grid-cols-3")
	assert.equal(totalsGrid(4).grid, "grid-cols-2 lg:grid-cols-4")
	assert.deepEqual([0, 1].map(totalsGrid(2).cell), ["", "border-l"])
	assert.match(totalsGrid(3).cell(2), /^col-span-2 .*md:col-span-1 /)
	assert.equal(totalsGrid(4).cell(2), "border-t lg:border-t-0 lg:border-l")
})

test("each app's people are counted from its own rows, those with no app among them", () => {
	const person = (ref: string) => ({ kind: "person", ref, id: ref, name: ref }) as UsageRow["who"]
	const rows = [
		row({ app: "chat", who: person("ada") }),
		row({ app: "chat", who: person("ana") }),
		row({ app: "chat", who: person("ada") }),
		row({ app: "ai-api", who: { kind: "key", ref: "key:1", name: "laptop" } as UsageRow["who"] }),
		row({ app: undefined, who: person("ben") }),
		row({ app: undefined, who: person("kim") }),
	]
	const counts = peopleByApp(rows)
	assert.equal(counts.get("chat"), 2)
	assert.equal(counts.get("ai-api"), 0)
	assert.equal(counts.get(""), 2)
})
