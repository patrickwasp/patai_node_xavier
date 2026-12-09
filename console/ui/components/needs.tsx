"use client"

import { createContext, type ReactNode, useContext, useState } from "react"

import { api } from "@/lib/api"
import { DISK_FULL } from "@/lib/health"
import { usePoll } from "@/lib/hooks"
import { needsOf, type NeedsInput } from "@/lib/needs"
import { readStatus } from "@/lib/report"
import { cn } from "@/lib/utils"

// How many things need an owner (patai_docs design/node-ui/plan.md, step 4, layout 2). Nothing shows while all is well;
// when something needs them, a count on the person button, on Console and on Status.

/** How often the count looks again. The node's own pages each look more often at what they show. */
const NEEDS_EVERY_MS = 60_000

const Needs = createContext(0)

export function useNeeds(): number {
  return useContext(Needs)
}

/** For an owner, counts what needs them from the node's own answers: Status, Updates and Backups. Its first look is
 * part of the page's one paint, so the count is there when the page shows. */
export function NeedsProvider({ owner, release, children }: { owner: boolean; release: string; children: ReactNode }) {
  const [count, setCount] = useState(0)
  usePoll(async () => {
    if (!owner) return
    const [status, updates, backups] = await Promise.allSettled([
      api<unknown>("/api/v1/status"),
      api<NeedsInput["updates"]>("/api/v1/updates"),
      api<NeedsInput["backups"]>("/api/v1/backups"),
    ])
    const answer = <T,>(result: PromiseSettledResult<T>) => (result.status === "fulfilled" ? result.value : null)
    const report = status.status === "fulfilled" ? readStatus(status.value).report : null
    setCount(needsOf({ report, release, updates: answer(updates), backups: answer(backups), full: DISK_FULL }).length)
  }, NEEDS_EVERY_MS)
  return <Needs.Provider value={owner ? count : 0}>{children}</Needs.Provider>
}

export function NeedsBadge({ count, className }: { count: number; className?: string }) {
  return (
    <span
      className={cn(
        "inline-grid h-5 min-w-5 shrink-0 place-items-center rounded-full bg-warn-text px-1.5 text-xs leading-none font-semibold text-background tabular-nums",
        className
      )}
    >
      {count}
      <span className="sr-only">{count === 1 ? " thing needs you" : " things need you"}</span>
    </span>
  )
}
