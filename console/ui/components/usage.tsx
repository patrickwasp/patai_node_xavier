"use client"

import { useCallback, useEffect, useMemo, useState } from "react"
import { RefreshCw } from "lucide-react"

import { ErrorNote } from "@/components/common"
import { columnsOf, DataTable } from "@/components/data-table"
import { Button } from "@/components/ui/button"
import { api, plainError } from "@/lib/api"
import { useLoad } from "@/lib/hooks"
import type { App, APIRequest, UsageAnswer, UsageRow } from "@/lib/types"
import { cn } from "@/lib/utils"

const number = (value: number) => value.toLocaleString()

const usageColumns = columnsOf<UsageRow>()

const whoName = (row: UsageRow) => {
  const who = row.who
  if (!who) return ""
  if (who.kind === "key") return who.deleted ? `${who.name} (deleted key)` : `${who.name} (key)`
  if (who.kind === "app") return `${who.name} itself`
  return who.name
}

const dollars = (row: UsageRow) =>
  row.cost_usd === 0 && row.cost_unknown === 0 ? "" : `≈ US$${row.cost_usd.toFixed(2)}${row.cost_unknown > 0 ? "+" : ""}`

const USAGE = usageColumns.columns([
  usageColumns.accessor((row) => row.day ?? "", { id: "day", header: "Day" }),
  usageColumns.accessor(whoName, { id: "who", header: "Who", meta: { facet: {} } }),
  usageColumns.accessor((row) => row.model ?? "", { id: "model", header: "Model", meta: { facet: {} } }),
  usageColumns.accessor("requests", { header: "Requests", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
  usageColumns.accessor("errors", { header: "Failed", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
  usageColumns.accessor("input_tokens", { header: "Tokens in", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
  usageColumns.accessor("cached_tokens", { header: "Cached", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
  usageColumns.accessor("output_tokens", { header: "Tokens out", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
  usageColumns.accessor("images", { header: "Images", meta: { numeric: true }, cell: (cell) => number(cell.getValue()) }),
  usageColumns.accessor("model_ms", {
    header: "Model time",
    enableGlobalFilter: false,
    meta: { numeric: true },
    cell: (cell) => seconds(cell.getValue()),
  }),
  usageColumns.accessor(dollars, { id: "cost", header: "Cost", meta: { numeric: true } }),
])

/** An app's use by day, person and model, for the last week. */
export function UsageTable({ app }: { app: string }) {
  const usage = useLoad<UsageAnswer>(`/api/v1/usage?days=7&by=day,who,model&app=${encodeURIComponent(app)}`)
  if (usage.error) return <ErrorNote>{usage.error}</ErrorNote>
  if (!usage.data) return null
  return (
    <DataTable
      id="usage"
      label="Use by day"
      data={usage.data.rows}
      columns={USAGE}
      rowId={(row) => `${row.day} ${row.who?.kind}:${row.who?.id ?? row.who?.name} ${row.model}`}
      empty="Nothing in the last 7 days."
      hidden={["cached_tokens", "images"]}
      sort={[{ id: "day", desc: true }]}
    />
  )
}

function seconds(millis: number): string {
  return millis < 1000 ? `${Math.round(millis)} ms` : `${(millis / 1000).toFixed(1)} s`
}

/** An app's requests and tokens today, in a line. */
export function TodayLine({ app }: { app: string }) {
  const usage = useLoad<UsageAnswer>(`/api/v1/usage?app=${encodeURIComponent(app)}`)
  if (!usage.data) return null
  const { requests, input_tokens, output_tokens, images } = usage.data.total
  return (
    <p className="text-sm text-muted-foreground">
      Today: {number(requests)} requests, {number(input_tokens + output_tokens)} tokens
      {images > 0 && `, ${number(images)} images`}
    </p>
  )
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
  const load = useCallback(async (before = 0) => {
    setBusy(true)
    try {
      const page = await api<APIRequest[]>(
        `/api/v1/api-requests?app=${encodeURIComponent(app.name)}&limit=${PAGE}${before ? `&before=${before}` : ""}`,
      )
      setLines((current) => (before ? [...(current ?? []), ...page] : page))
      setMore(page.length === PAGE)
      setError(null)
    } catch (failure) {
      setError(plainError(failure))
    } finally {
      setBusy(false)
    }
  }, [app.name])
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
      requestColumns.accessor("part", { header: "Part", meta: { facet: {} } }),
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
