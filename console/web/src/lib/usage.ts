// AI use (patai_docs notes/usage.md), as Patrick chose it on 2026-12-08: layout 1 of the usage mocks
// (design/node-ui/tools/usage-mock), one Usage page in the console with apps, people and models, each row opening a
// page of its own; each app's Today line on Apps; everyone's own use on Account; the node's time zone on System. These
// are the numbers, groups, names, periods and chart data; the pieces that show them are in components/usage/.
import type { UsageAnswer, UsageRow, UsageWho } from "./types.ts"

// ---- Numbers ----

const counting = new Intl.NumberFormat()
export const number = (value: number) => counting.format(value)

/** A count in three figures: 950, 12.3 k, 4.56 M. */
export function compact(value: number): string {
	if (value < 1000) return String(Math.round(value))
	if (value < 1e6) return `${Number((value / 1e3).toPrecision(3))} k`
	return `${Number((value / 1e6).toPrecision(3))} M`
}

export const tokensOf = (row: UsageRow) => row.input_tokens + row.output_tokens

/** What outside models cost, roughly: "+" while some use has no price, a dash when none has. Empty for none. */
export function dollars(row: UsageRow): string {
	if (!row.cost_usd && !row.cost_unknown) return ""
	if (!row.cost_usd) return "—"
	const more = row.cost_unknown ? "+" : ""
	return row.cost_usd < 0.005 ? `< US$0.01${more}` : `≈ US$${row.cost_usd.toFixed(2)}${more}`
}

export function hours(ms: number): string {
	if (ms >= 3.6e6) return `${Number((ms / 3.6e6).toPrecision(2))} h`
	if (ms >= 6e4) return `${Math.round(ms / 6e4)} min`
	return `${Math.round(ms / 1000)} s`
}

/** A request's time: 840 ms, 2.3 s. */
export function seconds(millis: number): string {
	return millis < 1000 ? `${Math.round(millis)} ms` : `${(millis / 1000).toFixed(1)} s`
}

export const plural = (n: number, one: string, many: string) => `${number(n)} ${n === 1 ? one : many}`

/** A row's use in one figure: its tokens, or its images, or its requests. */
export function figure(row: UsageRow): string {
	if (tokensOf(row)) return `${compact(tokensOf(row))} tokens`
	if (row.images) return plural(row.images, "image", "images")
	return plural(row.requests, "request", "requests")
}

/** How much a row is, to order rows and draw their share: tokens, else an image as 2,000 tokens, else requests. */
export const weight = (row: UsageRow) => tokensOf(row) || row.images * 2000 || row.requests

const NONE: UsageRow = {
	requests: 0,
	errors: 0,
	input_tokens: 0,
	cached_tokens: 0,
	output_tokens: 0,
	images: 0,
	model_ms: 0,
	cost_usd: 0,
	cost_unknown: 0,
}

export function sum(rows: UsageRow[]): UsageRow {
	const out = { ...NONE }
	for (const row of rows) {
		out.requests += row.requests
		out.errors += row.errors
		out.input_tokens += row.input_tokens
		out.cached_tokens += row.cached_tokens
		out.output_tokens += row.output_tokens
		out.images += row.images
		out.model_ms += row.model_ms
		out.cost_usd += row.cost_usd
		out.cost_unknown += row.cost_unknown
	}
	out.cost_usd = Math.round(out.cost_usd * 1e4) / 1e4
	return out
}

export type Group = { key: string; first: UsageRow; total: UsageRow }

/** Rows put together by a key, busiest first, each with its first row to name it. */
export function groupBy(rows: UsageRow[], key: (row: UsageRow) => string): Group[] {
	const groups = new Map<string, UsageRow[]>()
	for (const row of rows) {
		const k = key(row)
		groups.set(k, [...(groups.get(k) ?? []), row])
	}
	return [...groups]
		.map(([k, list]) => ({ key: k, first: list[0], total: sum(list) }))
		.sort((a, b) => weight(b.total) - weight(a.total))
}

// ---- Who, which model, which part ----

/** People and keys are named as they are now; an app's own work and removed people together. */
export function whoOf(who: UsageWho, roles: Map<string, string> = new Map()): { name: string; sub: string } {
	if (who.kind === "person") return { name: who.name, sub: roles.get(who.id ?? "") ?? "" }
	if (who.kind === "key") {
		const made = who.made_by ? ` · made by ${who.made_by}` : ""
		return { name: who.name, sub: `${who.deleted ? "Deleted key" : "Key"}${made}` }
	}
	if (who.kind === "app") return { name: `${who.name} itself`, sub: "Work for nobody" }
	return { name: "Removed people", sub: "Not named" }
}

/** A who's group: each app's own work is its own. */
export const whoKey = (row: UsageRow) => (row.who?.kind === "app" ? `app ${row.app}` : (row.who?.ref ?? ""))

export const whoHref = (row: UsageRow) =>
	row.who?.kind === "app"
		? `/usage/view/?who=app&app=${encodeURIComponent(row.app ?? "")}`
		: `/usage/view/?who=${encodeURIComponent(row.who?.ref ?? "")}`

export const modelName = (row: UsageRow) => row.model_name || row.model || "No model"
export const placeOf = (row: UsageRow) => (row.where === "node" ? "On the node" : row.where_name || row.where || "")

/** A part of an app's work: its name, and what it is where that isn't plain. */
export const PARTS: Record<string, [string, string?]> = {
	answer: ["Answers"],
	side: ["After answers", "Titles and memory"],
	upkeep: ["Memory upkeep", "Memory, tidied"],
	patbot: ["patbot"],
	task: ["Tasks"],
	worker: ["Workers", "Sent by a manager chat"],
	image: ["Images"],
	voice: ["Voice"],
	document: ["Documents", "Reading files"],
	code: ["Code"],
	search: ["Web search"],
	"warm-up": ["Warm-up", "Ready for the first answer"],
	other: ["Other"],
	"": ["Not named"],
}

/** The node's people, each one's role for their rows: Owner, Member, and which is you. */
export function rolesOf(people: { id: string; role: string }[], me: string): Map<string, string> {
	return new Map(people.map((p) => [p.id, `${p.role === "owner" ? "Owner" : "Member"}${p.id === me ? " · you" : ""}`]))
}

/** A row of use, as UsageList shows it: a name and what it is, then its figure and cost, and where it opens. */
export type Item = { key: string; name: string; sub?: string; row: UsageRow | null; href?: string; second?: string }

export function appItems(rows: UsageRow[], linked: boolean): Item[] {
	return groupBy(rows, (row) => row.app ?? "").map((g) => ({
		key: g.key,
		name: g.first.app_title || g.key,
		row: g.total,
		href: linked ? `/usage/view/?app=${encodeURIComponent(g.key)}` : undefined,
	}))
}

/** How many people used each app, by the same key appItems groups by: rows with no app make a group of their own. */
export function peopleByApp(rows: UsageRow[]): Map<string, number> {
	const people = new Map<string, Set<string>>()
	for (const row of rows) {
		const app = row.app ?? ""
		if (!people.has(app)) people.set(app, new Set())
		if (row.who?.kind === "person" && row.who.ref) people.get(app)!.add(row.who.ref)
	}
	return new Map([...people].map(([app, whom]) => [app, whom.size]))
}

export function whoItems(rows: UsageRow[], roles: Map<string, string>): Item[] {
	return groupBy(rows, whoKey).map((g) => ({ key: g.key, ...whoOf(g.first.who!, roles), row: g.total, href: whoHref(g.first) }))
}

export function modelItems(rows: UsageRow[], linked: boolean): Item[] {
	return groupBy(rows, (row) => `${row.model} ${row.where}`).map((g) => ({
		key: g.key,
		name: modelName(g.first),
		sub: placeOf(g.first),
		row: g.total,
		href: linked ? `/usage/view/?model=${encodeURIComponent(g.first.model ?? "")}` : undefined,
		second: linked && g.first.where === "node" && g.total.model_ms ? hours(g.total.model_ms) : undefined,
	}))
}

// ---- The period and the rest of a page's view, kept in its address ----

export type Period = "1" | "7" | "30" | "12m"
export const PERIODS: [Period, string][] = [
	["1", "Today"],
	["7", "7 days"],
	["30", "30 days"],
	["12m", "12 months"],
]
export const PERIOD_WORDS: Record<Period, string> = {
	"1": "today",
	"7": "in the last 7 days",
	"30": "in the last 30 days",
	"12m": "in the last 12 months",
}
export const periodQuery = (period: Period) => (period === "12m" ? "months=12" : `days=${period}`)

export type Where = "all" | "node" | "outside"
export type Split = "app" | "who"
export type Show = "chart" | "table"
export type Tab = "app" | "who" | "model"
export type View = { period: Period; where: Where; split: Split; show: Show; tab: Tab }
export const DEFAULT_VIEW: View = { period: "30", where: "all", split: "app", show: "chart", tab: "app" }

export const placeFilter = (where: Where) => (where === "all" ? "" : `&where=${where}`)

function pick<T extends string>(value: string | null, choices: readonly T[], fallback: T): T {
	return choices.includes(value as T) ? (value as T) : fallback
}

/** A page's query, as an address or a page's URL has it. */
export type Query = { get(name: string): string | null }

/** A page's view from its address. */
export function readView(q: Query): View {
	return {
		period: pick(q.get("period"), ["1", "7", "30", "12m"], DEFAULT_VIEW.period),
		where: pick(q.get("where"), ["all", "node", "outside"], DEFAULT_VIEW.where),
		split: pick(q.get("split"), ["app", "who"], DEFAULT_VIEW.split),
		show: pick(q.get("show"), ["chart", "table"], DEFAULT_VIEW.show),
		tab: pick(q.get("tab"), ["app", "who", "model"], DEFAULT_VIEW.tab),
	}
}

/** The address of a page in a view, so a reload or a link opens it again; what's as it starts isn't said, and the
 * rest of its query (what the page is of) stays. */
export function viewHref(url: { pathname: string; search: string }, view: View): string {
	const q = new URLSearchParams(url.search)
	for (const [name, value] of Object.entries(view)) {
		if (value === DEFAULT_VIEW[name as keyof View]) q.delete(name)
		else q.set(name, value)
	}
	const query = q.toString()
	return query ? `${url.pathname}?${query}` : url.pathname
}

// ---- A page of one app, one who or one model ----

export type Subject = { app?: string; who?: string; model?: string }
export type Kind = "app" | "who" | "model"

export function readSubject(q: Query): Subject {
	return { app: q.get("app") ?? undefined, who: q.get("who") ?? undefined, model: q.get("model") ?? undefined }
}

export const kindOf = (s: Subject): Kind => (s.who ? "who" : s.model ? "model" : "app")

// ---- The chart: tokens by day or month, stacked by app or by who, in greys and then hatches ----

export type Series = { key: string; name: string; look: number }
export type Bucket = { label: string; long: string }
export type ChartData = { buckets: Bucket[]; series: Series[]; values: number[][] }

export const LOOKS: { fill?: string; hatch?: string; angle?: number }[] = [
	{ fill: "var(--ink)" },
	{ fill: "var(--series-2)" },
	{ hatch: "var(--ink)", angle: 45 },
	{ hatch: "var(--series-2)", angle: -45 },
]

const shortDay = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" })
const longDay = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short" })
const shortMonth = new Intl.DateTimeFormat(undefined, { month: "short" })
const longMonth = new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric" })

const dateOf = (day: string) => {
	const [y, m, d] = day.split("-").map(Number)
	return new Date(y, m - 1, d || 1)
}
const pad = (n: number) => String(n).padStart(2, "0")
const dayText = (date: Date) => `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
const monthText = (date: Date) => `${date.getFullYear()}-${pad(date.getMonth() + 1)}`

/** An answer by day (or month) and a split, as bars: every day or month from its first to today, the three biggest
 * of the split on their own and the rest as Others. No split: one series. */
export function chartOf(answer: UsageAnswer, monthly: boolean, split: ((row: UsageRow) => [string, string]) | null): ChartData {
	const buckets: (Bucket & { at: string })[] = []
	const end = dateOf(answer.to)
	for (let at = dateOf(answer.from); at <= end; ) {
		if (monthly) {
			buckets.push({ at: monthText(at), label: shortMonth.format(at), long: longMonth.format(at) })
			at = new Date(at.getFullYear(), at.getMonth() + 1, 1)
		} else {
			const today = dayText(at) === answer.to
			buckets.push({ at: dayText(at), label: shortDay.format(at), long: longDay.format(at) + (today ? ", so far" : "") })
			at = new Date(at.getFullYear(), at.getMonth(), at.getDate() + 1)
		}
	}
	let series: Series[] = [{ key: "all", name: "Tokens", look: 0 }]
	let seriesOf = (_row: UsageRow) => "all"
	if (split) {
		const totals = new Map<string, { name: string; tokens: number }>()
		for (const row of answer.rows) {
			const [key, name] = split(row)
			const had = totals.get(key) ?? { name, tokens: 0 }
			totals.set(key, { name, tokens: had.tokens + tokensOf(row) })
		}
		const order = [...totals].filter(([, t]) => t.tokens > 0).sort((a, b) => b[1].tokens - a[1].tokens)
		const own = order.length > 4 ? order.slice(0, 3) : order
		series = own.map(([key, t], look) => ({ key, name: t.name, look }))
		if (order.length > 4) series.push({ key: "others", name: "Others", look: 3 })
		const kept = new Set(own.map(([key]) => key))
		seriesOf = (row) => (kept.has(split(row)[0]) ? split(row)[0] : "others")
	}
	const index = new Map(series.map((s, i) => [s.key, i]))
	const at = new Map(buckets.map((b, i) => [b.at, i]))
	const values = buckets.map(() => series.map(() => 0))
	for (const row of answer.rows) {
		const b = at.get((monthly ? row.month : row.day) ?? "")
		const s = index.get(seriesOf(row))
		if (b !== undefined && s !== undefined) values[b][s] += tokensOf(row)
	}
	return { buckets, series, values }
}

/** A chart split by app, or by who. */
export function splitBy(split: Split): (row: UsageRow) => [string, string] {
	return split === "app"
		? (row) => [row.app ?? "", row.app_title || row.app || ""]
		: (row) => [whoKey(row), whoOf(row.who!).name]
}

/**
 * The totals' grid for so many cells: one row of them on a desktop, with no empty columns, and at most two to a row on a
 * phone, where a third has a row of its own. Each cell's borders go between cells only.
 */
export function totalsGrid(count: number): { grid: string; cell: (i: number) => string } {
	if (count < 3) return { grid: count === 2 ? "grid-cols-2" : "grid-cols-1", cell: (i) => (i > 0 ? "border-l" : "") }
	if (count === 3) {
		const cells = ["", "border-l", "col-span-2 border-t md:col-span-1 md:border-t-0 md:border-l"]
		return { grid: "grid-cols-2 md:grid-cols-3", cell: (i) => cells[i] ?? "" }
	}
	// Four need the room a small window beside the side list doesn't have.
	const cells = ["", "border-l", "border-t lg:border-t-0 lg:border-l", "border-t border-l lg:border-t-0"]
	return { grid: "grid-cols-2 lg:grid-cols-4", cell: (i) => cells[i] ?? "" }
}
