"use client"

import {
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react"
import Link from "next/link"
import { ChevronRight, RefreshCw } from "lucide-react"

import { ErrorNote } from "@/components/common"
import { columnsOf, DataTable } from "@/components/data-table"
import { Button } from "@/components/ui/button"
import { api, plainError } from "@/lib/api"
import type { App, APIRequest, UsageAnswer, UsageRow, UsageWho } from "@/lib/types"
import { cn } from "@/lib/utils"

// AI use (patai_docs notes/usage.md), as Patrick chose it on 2026-12-08: layout 1 of the usage mocks
// (design/node-ui/tools/usage-mock), one Usage page in the console with apps, people and models, each row opening a
// page of its own; each app's Today line on Apps; everyone's own use on Account; the node's time zone on System.

/** Loads an answer, keeping the last one while the next comes, so a change of period never blanks the page. No path:
 * nothing yet. */
export function useAnswer<T>(path: string | null) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    if (path === null) return
    let live = true
    api<T>(path).then(
      (answer) => {
        if (!live) return
        setData(answer)
        setError(null)
      },
      (failure) => live && setError(plainError(failure))
    )
    return () => {
      live = false
    }
  }, [path])
  return { data, error }
}

// ---- Numbers ----

const counting = new Intl.NumberFormat()
export const number = (value: number) => counting.format(value)

/** A count in three figures: 950, 12.3 k, 4.56 M. */
export function compact(value: number): string {
  if (value < 1000) return String(Math.round(value))
  if (value < 1e6) return `${Number((value / 1e3).toPrecision(3))} k`
  return `${Number((value / 1e6).toPrecision(3))} M`
}

const tokensOf = (row: UsageRow) => row.input_tokens + row.output_tokens

/** What outside models cost, roughly: "+" while some use has no price, a dash when none has. Empty for none. */
export function dollars(row: UsageRow): string {
  if (!row.cost_usd && !row.cost_unknown) return ""
  if (!row.cost_usd) return "—"
  const more = row.cost_unknown ? "+" : ""
  return row.cost_usd < 0.005 ? `< US$0.01${more}` : `≈ US$${row.cost_usd.toFixed(2)}${more}`
}

function hours(ms: number): string {
  if (ms >= 3.6e6) return `${Number((ms / 3.6e6).toPrecision(2))} h`
  if (ms >= 6e4) return `${Math.round(ms / 6e4)} min`
  return `${Math.round(ms / 1000)} s`
}

const plural = (n: number, one: string, many: string) => `${number(n)} ${n === 1 ? one : many}`

/** A row's use in one figure: its tokens, or its images, or its requests. */
function figure(row: UsageRow): string {
  if (tokensOf(row)) return `${compact(tokensOf(row))} tokens`
  if (row.images) return plural(row.images, "image", "images")
  return plural(row.requests, "request", "requests")
}

/** How much a row is, to order rows and draw their share: tokens, else an image as 2,000 tokens, else requests. */
const weight = (row: UsageRow) => tokensOf(row) || row.images * 2000 || row.requests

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

function sum(rows: UsageRow[]): UsageRow {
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

/** Rows put together by a key, busiest first, each with its first row to name it. */
function groupBy(rows: UsageRow[], key: (row: UsageRow) => string): { key: string; first: UsageRow; total: UsageRow }[] {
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
const whoKey = (row: UsageRow) => (row.who?.kind === "app" ? `app ${row.app}` : (row.who?.ref ?? ""))

const whoHref = (row: UsageRow) =>
  row.who?.kind === "app"
    ? `/usage/view/?who=app&app=${encodeURIComponent(row.app ?? "")}`
    : `/usage/view/?who=${encodeURIComponent(row.who?.ref ?? "")}`

const modelName = (row: UsageRow) => row.model_name || row.model || "No model"
const placeOf = (row: UsageRow) => (row.where === "node" ? "On the node" : row.where_name || row.where || "")

const PARTS: Record<string, [string, string?]> = {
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

// ---- The period and the rest of a page's view, kept in its address ----

export type Period = "1" | "7" | "30" | "12m"
const PERIODS: [Period, string][] = [
  ["1", "Today"],
  ["7", "7 days"],
  ["30", "30 days"],
  ["12m", "12 months"],
]
const PERIOD_WORDS: Record<Period, string> = {
  "1": "today",
  "7": "in the last 7 days",
  "30": "in the last 30 days",
  "12m": "in the last 12 months",
}
const periodQuery = (period: Period) => (period === "12m" ? "months=12" : `days=${period}`)

type Where = "all" | "node" | "outside"
type View = { period: Period; where: Where; split: "app" | "who"; show: "chart" | "table"; tab: "app" | "who" | "model" }
const DEFAULT_VIEW: View = { period: "30", where: "all", split: "app", show: "chart", tab: "app" }

function pick<T extends string>(value: string | null, choices: readonly T[], fallback: T): T {
  return choices.includes(value as T) ? (value as T) : fallback
}

function readView(): View {
  const q = new URLSearchParams(window.location.search)
  return {
    period: pick(q.get("period"), ["1", "7", "30", "12m"], DEFAULT_VIEW.period),
    where: pick(q.get("where"), ["all", "node", "outside"], DEFAULT_VIEW.where),
    split: pick(q.get("split"), ["app", "who"], DEFAULT_VIEW.split),
    show: pick(q.get("show"), ["chart", "table"], DEFAULT_VIEW.show),
    tab: pick(q.get("tab"), ["app", "who", "model"], DEFAULT_VIEW.tab),
  }
}

/** The view in the address, so a reload or a link opens it again; what's as it starts isn't said. */
function keepView(view: View) {
  const q = new URLSearchParams(window.location.search)
  for (const [name, value] of Object.entries(view)) {
    if (value === DEFAULT_VIEW[name as keyof View]) q.delete(name)
    else q.set(name, value)
  }
  const query = q.toString()
  window.history.replaceState(null, "", query ? `?${query}` : window.location.pathname)
}

/** A page's view: read from the address once the page is in the browser, then kept there. */
function useView() {
  const [view, setView] = useState<View | null>(null)
  useEffect(() => setView(readView()), [])
  const change = useCallback((next: Partial<View>) => {
    setView((current) => {
      const view = { ...(current ?? DEFAULT_VIEW), ...next }
      keepView(view)
      return view
    })
  }, [])
  return [view, change] as const
}

// ---- Pieces ----

/** Choices in a row, the chosen one in ink. */
export function Segmented<T extends string>({
  label,
  options,
  value,
  onChange,
  size = "md",
  fill,
}: {
  label: string
  options: [T, string][]
  value: T
  onChange: (value: T) => void
  size?: "sm" | "md" | "lg"
  /** Across the whole width: always, or on a phone. */
  fill?: "always" | "phone"
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={cn(
        "inline-flex gap-0.5 rounded-full border bg-card p-[3px]",
        fill === "always" && "flex w-full",
        fill === "phone" && "flex w-full md:inline-flex md:w-auto"
      )}
    >
      {options.map(([option, text]) => (
        <button
          key={option}
          type="button"
          aria-pressed={option === value}
          onClick={() => onChange(option)}
          className={cn(
            "rounded-full font-medium whitespace-nowrap text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring",
            size === "sm" && "min-h-[30px] px-2.5 text-[0.75rem]",
            size === "md" && "min-h-[34px] px-3 text-xs",
            size === "lg" && "min-h-[38px] px-3 text-sm",
            fill === "always" && "flex-1",
            fill === "phone" && "flex-1 px-1.5 md:flex-none md:px-3",
            option === value && "bg-primary text-primary-foreground hover:text-primary-foreground"
          )}
        >
          {text}
        </button>
      ))}
    </div>
  )
}

const box = "overflow-hidden rounded-xl border bg-card"

/** The totals: requests, tokens, images, and outside models' cost or local models' time. */
function Totals({ total, cost, cells }: { total: UsageRow; cost: boolean; cells?: [string, string, string?][] }) {
  const shown: [string, string, string?][] = cells ?? [
    ["Requests", number(total.requests), total.errors ? `${number(total.errors)} failed` : "None failed"],
    ["Tokens", compact(tokensOf(total)), `${compact(total.input_tokens)} in · ${compact(total.output_tokens)} out`],
    ["Images", number(total.images), total.images ? "On the node" : ""],
    cost
      ? ["Outside models", dollars(total) || "US$0.00", total.cost_unknown ? "Some have no price" : "What the services bill"]
      : ["Model time", hours(total.model_ms), "Local models"],
  ]
  const three = shown.length === 3
  return (
    <div className={cn(box, "grid", three ? "grid-cols-3" : "grid-cols-2 md:grid-cols-4")}>
      {shown.map(([label, value, sub], i) => (
        <div
          key={label}
          className={cn(
            "grid min-w-0 content-start gap-0.5 px-4 py-3",
            i > 0 && (three ? "border-l" : ""),
            !three && i === 1 && "border-l",
            !three && i === 2 && "border-t md:border-t-0 md:border-l",
            !three && i === 3 && "border-t border-l md:border-t-0"
          )}
        >
          <span className="text-xs text-muted-foreground">{label}</span>
          <span className="text-lg leading-snug font-semibold tracking-tight tabular-nums md:text-xl">{value}</span>
          {sub && <span className="text-[0.75rem] text-muted-foreground tabular-nums">{sub}</span>}
        </div>
      ))}
    </div>
  )
}

type Item = { key: string; name: string; sub?: string; row: UsageRow | null; href?: string; second?: string }

/** Rows of use: a name and what it is, then its figure and cost; each a link to its own page where it has one. */
function UsageList({ items, share }: { items: Item[]; share?: boolean }) {
  const top = Math.max(1, ...items.map((item) => (item.row ? weight(item.row) : 0)))
  return (
    <div className={box}>
      {items.map((item) => {
        const inner = (
          <>
            <span className="grid min-w-0">
              <span className="truncate">{item.name}</span>
              {item.sub && <span className="truncate text-xs text-muted-foreground">{item.sub}</span>}
              {share && item.row && (
                <span className="mt-1.5 h-[3px] overflow-hidden rounded-sm bg-muted">
                  <span
                    className="block h-full bg-[var(--ink-tertiary)]"
                    style={{ width: `${Math.max(2, (weight(item.row) / top) * 100).toFixed(1)}%` }}
                  />
                </span>
              )}
            </span>
            {item.row ? (
              <span className="grid justify-items-end whitespace-nowrap tabular-nums">
                <span>{figure(item.row)}</span>
                <span className="text-xs text-muted-foreground">{item.second ?? dollars(item.row)}</span>
              </span>
            ) : (
              <span className="text-muted-foreground">No use</span>
            )}
            {item.href && <ChevronRight aria-hidden className="size-4 text-[var(--rule)]" />}
          </>
        )
        const look = cn(
          "grid min-h-14 items-center gap-3 border-t px-4 py-2 first:border-t-0",
          item.href ? "grid-cols-[minmax(0,1fr)_auto_1rem] hover:bg-muted" : "grid-cols-[minmax(0,1fr)_auto]",
          !item.row && "text-muted-foreground"
        )
        return item.href ? (
          <Link key={item.key} href={item.href} prefetch={false} className={look}>
            {inner}
          </Link>
        ) : (
          <div key={item.key} className={look}>
            {inner}
          </div>
        )
      })}
    </div>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="grid gap-2">
      <h2 className="px-1 font-mono text-[0.75rem] font-medium tracking-[0.16em] text-muted-foreground uppercase">{title}</h2>
      {children}
    </section>
  )
}

function Empty({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className={cn(box, "px-4 py-7 text-center text-muted-foreground")}>
      <p className="font-medium text-foreground">{title}</p>
      {children && <p>{children}</p>}
    </div>
  )
}

function ZoneNote({ zone, change }: { zone: string; change?: boolean }) {
  return (
    <p className="px-1 text-xs text-muted-foreground">
      Days turn at midnight, {zone}.{" "}
      {change && (
        <Link href="/system/#clock" prefetch={false} className="underline underline-offset-4 hover:text-foreground">
          Change
        </Link>
      )}
    </p>
  )
}

// ---- The chart: tokens by day or month, stacked by app or by who, in greys and then hatches ----

type Series = { key: string; name: string; look: number }
type Bucket = { label: string; long: string }
type ChartData = { buckets: Bucket[]; series: Series[]; values: number[][] }

const LOOKS: { fill?: string; hatch?: string; angle?: number }[] = [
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
function chartOf(answer: UsageAnswer, monthly: boolean, split: ((row: UsageRow) => [string, string]) | null): ChartData {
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

function Swatch({ look, id }: { look: number; id: string }) {
  const style = LOOKS[look]
  if (style.fill) return <span className="size-3 shrink-0 rounded-[3px]" style={{ background: style.fill }} />
  return (
    <svg className="size-3 shrink-0" viewBox="0 0 12 12" aria-hidden>
      <rect width="12" height="12" rx="3" fill={`url(#${id}-p${look})`} />
      <rect x=".5" y=".5" width="11" height="11" rx="2.5" fill="none" stroke={style.hatch} />
    </svg>
  )
}

function Patterns({ id }: { id: string }) {
  return (
    <defs>
      {LOOKS.map((look, i) =>
        look.hatch ? (
          <pattern
            key={i}
            id={`${id}-p${i}`}
            width="5"
            height="5"
            patternUnits="userSpaceOnUse"
            patternTransform={`rotate(${look.angle})`}
          >
            <rect width="5" height="5" fill="var(--card)" />
            <rect width="2" height="5" fill={look.hatch} />
          </pattern>
        ) : null
      )}
    </defs>
  )
}

const HEIGHT = 176

function Bars({ data, focus, onFocus, label }: { data: ChartData; focus: number; onFocus: (i: number) => void; label: string }) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, "")
  const holder = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(0)
  // Measured before it's painted, so it's drawn at its width the first time.
  useLayoutEffect(() => {
    const el = holder.current
    if (!el) return
    setWidth(el.clientWidth)
    const watch = new ResizeObserver(() => setWidth(el.clientWidth))
    watch.observe(el)
    return () => watch.disconnect()
  }, [])
  const W = Math.max(200, width - 8)
  const H = HEIGHT
  const L = 44
  const B = 22
  const T = 10
  const R = 4
  const n = data.buckets.length
  const stacks = data.values.map((v) => v.reduce((a, x) => a + x, 0))
  const raw = Math.max(1, ...stacks)
  const p = Math.pow(10, Math.floor(Math.log10(raw)))
  const top = [1, 2, 2.5, 5, 10].map((s) => s * p).find((t) => t >= raw) ?? raw
  const y = (v: number) => T + (H - T - B) * (1 - v / top)
  const cw = (W - L - R) / n
  const bw = Math.max(2, Math.min(28, cw * 0.66))
  const at = (event: PointerEvent<SVGSVGElement>) => {
    const r = event.currentTarget.getBoundingClientRect()
    return Math.max(0, Math.min(n - 1, Math.floor(((event.clientX - r.left) * (W / r.width) - L) / cw)))
  }
  const key = (event: KeyboardEvent<SVGSVGElement>) => {
    if (event.key === "ArrowLeft") onFocus(Math.max(0, focus - 1))
    if (event.key === "ArrowRight") onFocus(Math.min(n - 1, focus + 1))
  }
  const labelAt = (i: number, anchor: "start" | "middle" | "end") => (
    <text
      key={`x${i}`}
      x={(L + (i + 0.5) * cw + (anchor === "start" ? -cw / 2 : anchor === "end" ? cw / 2 : 0)).toFixed(1)}
      y={H - 6}
      textAnchor={anchor}
    >
      {data.buckets[i].label}
    </text>
  )
  const xLabels =
    n === 12
      ? [0, 3, 6, 9, 11].map((i) => labelAt(i, i === 0 ? "start" : i === 11 ? "end" : "middle"))
      : n <= 7
        ? data.buckets.map((_, i) => labelAt(i, "middle"))
        : [labelAt(0, "start"), labelAt(Math.floor(n / 2), "middle"), labelAt(n - 1, "end")]
  return (
    <div ref={holder} className="pr-2" style={{ height: H, touchAction: "pan-y" }}>
      {width > 0 && (
        <svg
          viewBox={`0 0 ${W} ${H}`}
          preserveAspectRatio="none"
          tabIndex={0}
          role="img"
          aria-label={label}
          className="block size-full overflow-visible rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring [&_text]:fill-muted-foreground [&_text]:text-[11px] [&_text]:tabular-nums"
          onPointerMove={(event) => onFocus(at(event))}
          onPointerDown={(event) => onFocus(at(event))}
          onKeyDown={key}
        >
          <Patterns id={id} />
          {[0, top / 2, top].map((t) => (
            <g key={t}>
              <line x1={L} x2={W - R} y1={y(t)} y2={y(t)} stroke={t ? "var(--border)" : "var(--rule)"} />
              <text x={L - 6} y={y(t) + 4} textAnchor="end">
                {t ? compact(t) : "0"}
              </text>
            </g>
          ))}
          {data.buckets.map((_, i) => (
            <rect
              key={`c${i}`}
              x={L + i * cw}
              y={T}
              width={cw}
              height={H - T - B}
              fill={i === focus ? "var(--muted)" : "transparent"}
            />
          ))}
          {data.values.map((values, i) => {
            const bx = L + i * cw + (cw - bw) / 2
            let base = y(0)
            const live = values.map((v, s) => [v, s] as const).filter(([v]) => v > 0)
            return live.map(([v, s], j) => {
              const h = Math.max(1, y(0) - y(v))
              const gap = j > 0 ? 2 : 0
              const yy = base - h
              const hh = Math.max(0.5, h - gap)
              base = yy
              const look = LOOKS[data.series[s].look]
              const fill = look.fill ?? `url(#${id}-p${data.series[s].look})`
              const stroke = look.hatch ? { stroke: look.hatch, strokeWidth: 1 } : {}
              const r = j === live.length - 1 ? Math.min(3, bw / 2, hh) : 0
              return r ? (
                <path
                  key={`b${i}-${s}`}
                  d={`M${bx} ${yy + hh}V${yy + r}q0 -${r} ${r} -${r}h${bw - 2 * r}q${r} 0 ${r} ${r}V${yy + hh}Z`}
                  fill={fill}
                  pointerEvents="none"
                  {...stroke}
                />
              ) : (
                <rect key={`b${i}-${s}`} x={bx} y={yy} width={bw} height={hh} fill={fill} pointerEvents="none" {...stroke} />
              )
            })
          })}
          {xLabels}
        </svg>
      )}
    </div>
  )
}

/** Tokens by day or month, as bars or as a table; the day under the pointer (today at first) read out above. */
function TokenChart({
  data,
  monthly,
  show,
  onShow,
  split,
  onSplit,
}: {
  data: ChartData
  monthly: boolean
  show: "chart" | "table"
  onShow: (show: "chart" | "table") => void
  split?: "app" | "who"
  onSplit?: (split: "app" | "who") => void
}) {
  const id = useId().replace(/[^a-zA-Z0-9]/g, "")
  const [focus, setFocus] = useState(data.buckets.length - 1)
  const unit = monthly ? "month" : "day"
  const several = data.series.length > 1
  const values = data.values[focus] ?? []
  const total = values.reduce((a, x) => a + x, 0)
  return (
    <section className={box}>
      <div className="flex flex-wrap items-center justify-between gap-2 px-4 pt-3">
        <h2 className="font-medium">Tokens by {unit}</h2>
        <div className="flex flex-wrap gap-1.5">
          {split && onSplit && (
            <Segmented
              label="Split"
              size="sm"
              value={split}
              onChange={onSplit}
              options={[
                ["app", "By app"],
                ["who", "By person"],
              ]}
            />
          )}
          <Segmented
            label="Show"
            size="sm"
            value={show}
            onChange={onShow}
            options={[
              ["chart", "Chart"],
              ["table", "Table"],
            ]}
          />
        </div>
      </div>
      {show === "table" ? (
        <div className="mt-3 max-h-[340px] overflow-auto border-t">
          <table className="w-full border-collapse text-xs tabular-nums">
            <thead>
              <tr className="[&>th]:sticky [&>th]:top-0 [&>th]:bg-card [&>th]:px-4 [&>th]:py-2 [&>th]:text-right [&>th]:font-medium [&>th]:whitespace-nowrap [&>th]:text-muted-foreground [&>th:first-child]:text-left">
                <th>{monthly ? "Month" : "Day"}</th>
                {several && data.series.map((s) => <th key={s.key}>{s.name}</th>)}
                <th>Tokens</th>
              </tr>
            </thead>
            <tbody>
              {data.buckets
                .map((bucket, i) => [bucket, data.values[i]] as const)
                .reverse()
                .map(([bucket, v]) => (
                  <tr
                    key={bucket.long}
                    className="border-t [&>td]:px-4 [&>td]:py-2 [&>td]:text-right [&>td]:whitespace-nowrap [&>td:first-child]:text-left"
                  >
                    <td>{bucket.long}</td>
                    {several && v.map((x, i) => <td key={i}>{number(x)}</td>)}
                    <td>{number(v.reduce((a, x) => a + x, 0))}</td>
                  </tr>
                ))}
            </tbody>
          </table>
        </div>
      ) : (
        <>
          <div className="flex min-h-[30px] flex-wrap items-baseline gap-x-3.5 gap-y-1 px-4 pt-2 text-xs">
            <span className="text-muted-foreground">{data.buckets[focus]?.long}</span>
            <span className="font-semibold tabular-nums">{compact(total)} tokens</span>
          </div>
          <Bars data={data} focus={focus} onFocus={setFocus} label={`Tokens by ${unit}`} />
          {several ? (
            <div className="flex min-h-[30px] flex-wrap gap-x-3.5 gap-y-1 px-4 pt-1 pb-3 text-xs">
              <svg width="0" height="0" className="absolute" aria-hidden>
                <Patterns id={id} />
              </svg>
              {data.series.map((s, i) => (
                <span key={s.key} className="inline-flex items-center gap-1.5">
                  <Swatch look={s.look} id={id} />
                  {s.name} <span className="text-muted-foreground tabular-nums">{compact(values[i] ?? 0)}</span>
                </span>
              ))}
            </div>
          ) : (
            <div className="h-3" />
          )}
        </>
      )}
    </section>
  )
}

// ---- The Usage page ----

const placeFilter = (where: Where) => (where === "all" ? "" : `&where=${where}`)

function Controls({ view, change, outside }: { view: View; change: (next: Partial<View>) => void; outside: boolean }) {
  return (
    <div className="flex flex-wrap gap-2">
      <Segmented label="Period" fill="phone" value={view.period} onChange={(period) => change({ period })} options={PERIODS} />
      {outside && (
        <Segmented
          label="Models"
          value={view.where}
          onChange={(where) => change({ where })}
          options={[
            ["all", "All models"],
            ["node", "Local"],
            ["outside", "Outside"],
          ]}
        />
      )}
    </div>
  )
}

type Someone = { id: string; name: string; role: string }

/** The node's people, and each one's role for their rows: Owner, Member, and which is you. */
function usePeople(me: string) {
  const people = useAnswer<{ people: Someone[] }>("/api/v1/people")
  const roles = useMemo(() => {
    if (!people.data) return null
    return new Map(
      people.data.people.map((p) => [p.id, `${p.role === "owner" ? "Owner" : "Member"}${p.id === me ? " · you" : ""}`])
    )
  }, [people.data, me])
  return { people: people.data?.people ?? null, roles, error: people.error }
}

/** The console's Usage page: totals, tokens by day, and the busiest apps, people and models. */
export function UsageOverview({ me }: { me: string }) {
  const [view, change] = useView()
  const list = useAnswer<UsageAnswer>(view && `/api/v1/usage?${periodQuery(view.period)}&by=app,who,model,where${placeFilter(view.where)}`)
  const monthly = view?.period === "12m"
  const chart = useAnswer<UsageAnswer>(
    view && view.period !== "1"
      ? `/api/v1/usage?${periodQuery(view.period)}&by=${monthly ? "month" : "day"},${view.split}${placeFilter(view.where)}`
      : null
  )
  const { people, roles, error: peopleError } = usePeople(me)
  const error = list.error ?? chart.error ?? peopleError
  if (error) return <ErrorNote>{error}</ErrorNote>
  if (!view || !list.data || !roles || !people || (view.period !== "1" && !chart.data)) return null
  const answer = list.data
  const rows = answer.rows
  const outside = answer.outside || rows.some((row) => row.where !== "node")
  const head = <Controls view={view} change={change} outside={outside} />
  if (answer.total.requests === 0) {
    return (
      <>
        {head}
        {view.period === "12m" && view.where === "all" ? (
          <Empty title="No AI use yet.">It shows here once someone uses an app.</Empty>
        ) : (
          <Empty title={`No AI use ${PERIOD_WORDS[view.period]}.`}>Try a longer period.</Empty>
        )}
        <ZoneNote zone={answer.zone} change />
      </>
    )
  }
  let items: Item[]
  if (view.tab === "app") {
    items = groupBy(rows, (row) => row.app ?? "").map((g) => {
      const people = new Set(rows.filter((row) => row.app === g.key && row.who?.kind === "person").map((row) => row.who?.ref))
      return {
        key: g.key,
        name: g.first.app_title || g.key,
        sub: plural(people.size, "person", "people"),
        row: g.total,
        href: `/usage/view/?app=${encodeURIComponent(g.key)}`,
      }
    })
  } else if (view.tab === "who") {
    items = groupBy(rows, whoKey).map((g) => ({
      key: g.key,
      ...whoOf(g.first.who!, roles),
      row: g.total,
      href: whoHref(g.first),
    }))
    const used = new Set(rows.map((row) => row.who?.id))
    for (const person of people.filter((p) => !used.has(p.id))) {
      items.push({ key: `none ${person.id}`, name: person.name, sub: roles.get(person.id), row: null })
    }
  } else {
    items = groupBy(rows, (row) => `${row.model} ${row.where}`).map((g) => ({
      key: g.key,
      name: modelName(g.first),
      sub: placeOf(g.first),
      row: g.total,
      href: `/usage/view/?model=${encodeURIComponent(g.first.model ?? "")}`,
      second: g.first.where === "node" && g.total.model_ms ? hours(g.total.model_ms) : undefined,
    }))
  }
  const splitOf = (row: UsageRow): [string, string] =>
    view.split === "app" ? [row.app ?? "", row.app_title || row.app || ""] : [whoKey(row), whoOf(row.who!).name]
  return (
    <>
      {head}
      <Totals total={answer.total} cost={outside && view.where !== "node"} />
      {chart.data && view.period !== "1" && (
        <TokenChart
          key={`${chart.data.from} ${chart.data.to} ${view.split} ${view.where}`}
          data={chartOf(chart.data, monthly, splitOf)}
          monthly={monthly}
          show={view.show}
          onShow={(show) => change({ show })}
          split={view.split}
          onSplit={(split) => change({ split })}
        />
      )}
      <Segmented
        label="Show"
        size="lg"
        fill="always"
        value={view.tab}
        onChange={(tab) => change({ tab, split: tab === "model" ? view.split : tab })}
        options={[
          ["app", "Apps"],
          ["who", "People"],
          ["model", "Models"],
        ]}
      />
      <UsageList items={items} share />
      <ZoneNote zone={answer.zone} change />
    </>
  )
}

// ---- A page of one app, one who or one model ----

type Subject = { app?: string; who?: string; model?: string }

function readSubject(): Subject {
  const q = new URLSearchParams(window.location.search)
  return { app: q.get("app") ?? undefined, who: q.get("who") ?? undefined, model: q.get("model") ?? undefined }
}

const subjectQuery = (s: Subject) =>
  [s.app && `app=${encodeURIComponent(s.app)}`, s.who && `who=${encodeURIComponent(s.who)}`, s.model && `model=${encodeURIComponent(s.model)}`]
    .filter(Boolean)
    .join("&")

/** One app's, who's or model's use: its totals and days, and the others it's made of. */
export function UsageDetail({ me }: { me: string }) {
  const [view, change] = useView()
  const [subject, setSubject] = useState<Subject | null>(null)
  useEffect(() => setSubject(readSubject()), [])
  const kind = subject?.who ? "who" : subject?.model ? "model" : "app"
  const filter = subject ? subjectQuery(subject) : ""
  const where = view && kind !== "model" ? placeFilter(view.where) : ""
  // Who or what it is, from the last 13 months, whatever the period.
  const named = useAnswer<UsageAnswer>(
    subject ? `/api/v1/usage?months=13&by=${kind === "who" ? "who,app" : kind === "model" ? "model,where" : "app"}&${filter}` : null
  )
  const list = useAnswer<UsageAnswer>(
    view && subject ? `/api/v1/usage?${periodQuery(view.period)}&by=app,who,part,model,where&${filter}${where}` : null
  )
  const monthly = view?.period === "12m"
  const splitBy = kind === "app" ? "who" : "app"
  const chart = useAnswer<UsageAnswer>(
    view && subject && view.period !== "1"
      ? `/api/v1/usage?${periodQuery(view.period)}&by=${monthly ? "month" : "day"},${splitBy}&${filter}${where}`
      : null
  )
  const { roles, error: peopleError } = usePeople(me)
  const error = named.error ?? list.error ?? chart.error ?? peopleError
  if (error) return <ErrorNote>{error}</ErrorNote>
  if (!view || !subject || !named.data || !list.data || !roles || (view.period !== "1" && !chart.data)) return null

  const first = named.data.rows[0]
  let title = subject.app ?? subject.who ?? subject.model ?? ""
  let lede = ""
  if (first && kind === "app") title = first.app_title || title
  if (first && kind === "who" && first.who) ({ name: title, sub: lede } = whoOf(first.who, roles))
  if (first && kind === "model") {
    title = modelName(first)
    lede =
      first.where === "node"
        ? "On the node"
        : first.price_in !== undefined && first.price_out !== undefined
          ? `${placeOf(first)} · US$${first.price_in} in, US$${first.price_out} out a million tokens`
          : `${placeOf(first)} · No price`
  }
  const isOutside = kind === "model" ? first?.where !== undefined && first.where !== "node" : list.data.outside
  const head = (
    <>
      <div className="grid gap-1">
        <h1 className="text-xl font-semibold">{title}</h1>
        {lede && <p className="text-xs text-muted-foreground">{lede}</p>}
      </div>
      <Controls view={view} change={change} outside={kind !== "model" && isOutside} />
    </>
  )
  const rows = list.data.rows
  if (list.data.total.requests === 0) {
    return (
      <>
        {head}
        <Empty title={`No AI use ${PERIOD_WORDS[view.period]}.`}>Try a longer period.</Empty>
      </>
    )
  }
  const apps = (
    <Section title="Apps">
      <UsageList
        items={groupBy(rows, (row) => row.app ?? "").map((g) => ({
          key: g.key,
          name: g.first.app_title || g.key,
          row: g.total,
          href: subject.app ? undefined : `/usage/view/?app=${encodeURIComponent(g.key)}`,
        }))}
      />
    </Section>
  )
  const who = (
    <Section title="Who">
      <UsageList
        items={groupBy(rows, whoKey).map((g) => ({
          key: g.key,
          ...whoOf(g.first.who!, roles),
          row: g.total,
          href: whoHref(g.first),
        }))}
      />
    </Section>
  )
  const models = (
    <Section title="Models">
      <UsageList
        items={groupBy(rows, (row) => `${row.model} ${row.where}`).map((g) => ({
          key: g.key,
          name: modelName(g.first),
          sub: placeOf(g.first),
          row: g.total,
          href: `/usage/view/?model=${encodeURIComponent(g.first.model ?? "")}`,
          second: g.first.where === "node" && g.total.model_ms ? hours(g.total.model_ms) : undefined,
        }))}
      />
    </Section>
  )
  const parts = groupBy(rows, (row) => row.part ?? "")
  const splitOf = (row: UsageRow): [string, string] =>
    splitBy === "app" ? [row.app ?? "", row.app_title || row.app || ""] : [whoKey(row), whoOf(row.who!).name]
  return (
    <>
      {head}
      <Totals total={list.data.total} cost={isOutside && view.where !== "node"} />
      {chart.data && view.period !== "1" && (
        <TokenChart
          key={`${chart.data.from} ${chart.data.to} ${view.where}`}
          data={chartOf(chart.data, monthly, splitOf)}
          monthly={monthly}
          show={view.show}
          onShow={(show) => change({ show })}
        />
      )}
      {kind === "app" && !subject.who && parts.some((g) => g.key !== "") && (
        <Section title="Parts">
          <UsageList
            items={parts.map((g) => ({
              key: g.key,
              name: PARTS[g.key]?.[0] ?? g.key,
              sub: PARTS[g.key]?.[1],
              row: g.total,
            }))}
          />
        </Section>
      )}
      {kind === "app" && !subject.who && who}
      {kind === "app" && models}
      {kind === "who" && !subject.app && apps}
      {kind === "who" && models}
      {kind === "model" && apps}
      {kind === "model" && who}
      {kind === "app" && !subject.who && (
        <p className="px-1 text-xs text-muted-foreground">
          <Link
            href={`/apps/app/?name=${encodeURIComponent(subject.app ?? "")}&tab=requests`}
            prefetch={false}
            className="underline underline-offset-4 hover:text-foreground"
          >
            Requests
          </Link>
          , a line each, are on {title}&apos;s page.
        </p>
      )}
    </>
  )
}

// ---- Everyone's own: Account ----

/** A person's own AI use, today or in the last 30 days, by app and model. */
export function OwnUsage() {
  const [span, setSpan] = useState<"1" | "30">("30")
  const list = useAnswer<UsageAnswer>(`/_patai/api/usage?days=${span}&by=app,model,where`)
  const chart = useAnswer<UsageAnswer>(span === "30" ? "/_patai/api/usage?days=30&by=day" : null)
  if (list.error) return <ErrorNote>{list.error}</ErrorNote>
  if (!list.data || (span === "30" && !chart.data)) return null
  const { total, rows, zone } = list.data
  const cells: [string, string][] = [
    ["Requests", number(total.requests)],
    ["Tokens", compact(tokensOf(total))],
    ...(total.images ? [["Images", number(total.images)] as [string, string]] : []),
    ...(dollars(total) ? [["Outside models", dollars(total)] as [string, string]] : []),
  ]
  return (
    <section className="grid gap-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-base font-semibold">Your AI use</h2>
        <Segmented
          label="Period"
          value={span}
          onChange={setSpan}
          options={[
            ["1", "Today"],
            ["30", "30 days"],
          ]}
        />
      </div>
      {total.requests === 0 ? (
        <Empty title={span === "1" ? "No AI use today." : "No AI use in the last 30 days."}>
          Answers from the phone&apos;s own model aren&apos;t counted.
        </Empty>
      ) : (
        <>
          <Totals total={total} cost={false} cells={cells} />
          {span === "30" && chart.data && (
            <TokenChart key={chart.data.to} data={chartOf(chart.data, false, null)} monthly={false} show="chart" onShow={() => {}} />
          )}
          <Section title="Apps">
            <UsageList
              items={groupBy(rows, (row) => row.app ?? "").map((g) => ({ key: g.key, name: g.first.app_title || g.key, row: g.total }))}
            />
          </Section>
          <Section title="Models">
            <UsageList
              items={groupBy(rows, (row) => `${row.model} ${row.where}`).map((g) => ({
                key: g.key,
                name: modelName(g.first),
                sub: placeOf(g.first),
                row: g.total,
              }))}
            />
          </Section>
          <ZoneNote zone={zone} />
        </>
      )}
    </section>
  )
}

// ---- Apps: each app's Today ----

/** An app's requests, tokens, images and cost today, in a line. */
export function TodayLine({ row }: { row: UsageRow | undefined }) {
  if (!row || row.requests === 0) return <p className="text-xs text-muted-foreground tabular-nums">Today: nothing yet</p>
  const bits = [plural(row.requests, "request", "requests"), `${compact(tokensOf(row))} tokens`]
  if (row.images) bits.push(plural(row.images, "image", "images"))
  if (dollars(row)) bits.push(dollars(row))
  return <p className="text-xs text-muted-foreground tabular-nums">Today: {bits.join(" · ")}</p>
}

// ---- An app's requests, a line each ----

function seconds(millis: number): string {
  return millis < 1000 ? `${Math.round(millis)} ms` : `${(millis / 1000).toFixed(1)} s`
}

const PAGE = 50

const moment = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium" })

const requestColumns = columnsOf<APIRequest>()

/** A line for each request, newest first: never what was asked or answered. */
export function RequestLog({ app }: { app: App }) {
  const [lines, setLines] = useState<APIRequest[] | null>(null)
  const [more, setMore] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const load = useCallback(
    async (before = 0) => {
      setBusy(true)
      try {
        const page = await api<APIRequest[]>(
          `/api/v1/api-requests?app=${encodeURIComponent(app.name)}&limit=${PAGE}${before ? `&before=${before}` : ""}`
        )
        setLines((current) => (before ? [...(current ?? []), ...page] : page))
        setMore(page.length === PAGE)
        setError(null)
      } catch (failure) {
        setError(plainError(failure))
      } finally {
        setBusy(false)
      }
    },
    [app.name]
  )
  useEffect(() => void load(), [load])
  const columns = useMemo(() => {
    const title = (name: string) => app.apis.find((item) => item.name === name)?.title ?? name
    return requestColumns.columns([
      requestColumns.accessor((line) => Date.parse(line.at), {
        id: "at",
        header: "Time",
        enableGlobalFilter: false,
        meta: { className: "text-xs text-muted-foreground tabular-nums" },
        cell: (cell) => moment.format(new Date(cell.row.original.at)),
      }),
      requestColumns.accessor((line) => title(line.api), { id: "api", header: "API", meta: { facet: {} } }),
      requestColumns.accessor((line) => (line.key === "" ? "A removed person" : line.key), {
        id: "key",
        header: "From",
        meta: { facet: {} },
      }),
      requestColumns.accessor((line) => PARTS[line.part]?.[0] ?? line.part, { id: "part", header: "Part", meta: { facet: {} } }),
      requestColumns.accessor("endpoint", { header: "Endpoint", meta: { className: "font-mono text-xs" } }),
      requestColumns.accessor("model", { header: "Model", meta: { facet: {} } }),
      requestColumns.accessor("status", {
        header: "Status",
        meta: { facet: {}, numeric: true },
        cell: (cell) => <span className={cn(cell.getValue() >= 400 && "text-destructive")}>{cell.getValue()}</span>,
      }),
      requestColumns.accessor("input_tokens", { header: "Tokens in", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
      requestColumns.accessor("output_tokens", { header: "Tokens out", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
      requestColumns.accessor("images", { header: "Images", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
      requestColumns.accessor("millis", {
        header: "Took",
        enableGlobalFilter: false,
        meta: { numeric: true },
        cell: (cell) => seconds(cell.getValue()),
      }),
    ])
  }, [app.apis])
  return (
    <>
      <ErrorNote>{error}</ErrorNote>
      {lines && (
        <DataTable
          id="requests"
          label="Requests"
          data={lines}
          columns={columns}
          rowId={(line) => String(line.id)}
          empty="No requests yet."
          hidden={["endpoint", "images", "part"]}
          sort={[{ id: "at", desc: true }]}
          more={
            <>
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => void load()}>
                <RefreshCw aria-hidden />
                Refresh
              </Button>
              {more && (
                <Button size="sm" variant="outline" disabled={busy} onClick={() => void load(lines[lines.length - 1].id)}>
                  Load older
                </Button>
              )}
            </>
          }
        />
      )}
    </>
  )
}
