"use client"

import { type ReactNode, useEffect, useId, useState, useSyncExternalStore } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import {
  Activity,
  ArrowDownToLine,
  Boxes,
  ChartColumn,
  ChevronLeft,
  ChevronRight,
  DatabaseBackup,
  KeyRound,
  type LucideIcon,
  ScrollText,
  Search,
  Server,
  Users,
} from "lucide-react"

import { PageTitle } from "@/components/common"
import { NeedsBadge, useNeeds } from "@/components/needs"
import { CONSOLE_HOME, consolePageOf, type ConsolePage, findPages } from "@/lib/console"
import { usePath } from "@/lib/hooks"
import { cn } from "@/lib/utils"

// The console's way around (patai_docs design/node-ui/plan.md, step 4, layout 2): on a desktop its pages in a list down
// the side of every console page; on a phone that list is the console's first page, and each page has a back arrow.

const ICONS: Record<string, LucideIcon> = {
  "/status/": Activity,
  "/people/": Users,
  "/apps/": Boxes,
  "/usage/": ChartColumn,
  "/access/": KeyRound,
  "/updates/": ArrowDownToLine,
  "/backups/": DatabaseBackup,
  "/system/": Server,
  "/logs/": ScrollText,
}

/** Wide enough for the list beside the page: Tailwind's md. */
const WIDE = "(min-width: 48rem)"

/** Whether the list fits beside the page. False until the browser says, as on the server. */
export function useWide(): boolean {
  return useSyncExternalStore(
    (changed) => {
      const query = window.matchMedia(WIDE)
      query.addEventListener("change", changed)
      return () => query.removeEventListener("change", changed)
    },
    () => window.matchMedia(WIDE).matches,
    () => false
  )
}

/** Where Console goes: Status on a desktop, where the list is beside it; the list itself on a phone. */
export function consoleEntry(): string {
  return window.matchMedia(WIDE).matches ? "/status/" : CONSOLE_HOME
}

export function BackLink({ href, children, className }: { href: string; children: ReactNode; className?: string }) {
  return (
    <Link
      href={href}
      prefetch={false}
      className={cn(
        "-ml-2 inline-flex min-h-11 items-center gap-0.5 self-start justify-self-start rounded-md pr-2 text-sm font-medium text-muted-foreground hover:text-foreground",
        className
      )}
    >
      <ChevronLeft aria-hidden className="size-5" />
      {children}
    </Link>
  )
}

function Find({ query, onQuery }: { query: string; onQuery: (query: string) => void }) {
  const id = useId()
  return (
    <label
      htmlFor={id}
      className="flex h-10 items-center gap-2 rounded-lg border bg-card px-3 text-muted-foreground focus-within:ring-2 focus-within:ring-ring"
    >
      <Search aria-hidden className="size-4 shrink-0" />
      <input
        id={id}
        type="search"
        value={query}
        onChange={(event) => onQuery(event.target.value)}
        placeholder="Find a setting"
        aria-label="Find a setting"
        autoComplete="off"
        className="h-full w-full min-w-0 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
      />
    </label>
  )
}

const NoMatch = () => <p className="px-3 text-sm text-muted-foreground">No match.</p>

/** Status says how many things need the owner, when any do. */
function StatusCount({ page, className }: { page: ConsolePage; className?: string }) {
  const needs = useNeeds()
  return page.href === "/status/" && needs > 0 ? <NeedsBadge count={needs} className={className} /> : null
}

/** The list down the side of every console page, on a desktop. */
function SideList() {
  const path = usePath()
  const here = consolePageOf(path)
  const [query, setQuery] = useState("")
  const groups = findPages(query)
  return (
    <nav
      aria-label="Console"
      className="sticky top-[calc(3.5rem+env(safe-area-inset-top)+1.5rem)] hidden content-start gap-3 self-start md:grid"
    >
      <BackLink href="/">Apps</BackLink>
      <Find query={query} onQuery={setQuery} />
      {groups.length === 0 ? (
        <NoMatch />
      ) : (
        groups.map((group) => (
          <ul key={group[0].href} className="grid gap-0.5">
            {group.map((page) => {
              const Icon = ICONS[page.href]
              const current = here?.href === page.href
              return (
                <li key={page.href}>
                  <Link
                    href={page.href}
                    prefetch={false}
                    aria-current={current ? (path === page.href.slice(0, -1) ? "page" : "true") : undefined}
                    className={cn(
                      "flex min-h-10 items-center gap-3 rounded-md px-3 text-sm text-muted-foreground hover:bg-muted hover:text-foreground",
                      current && "bg-muted font-medium text-foreground"
                    )}
                  >
                    <Icon aria-hidden className="size-4 shrink-0" />
                    {page.label}
                    <StatusCount page={page} className="ml-auto" />
                  </Link>
                </li>
              )
            })}
          </ul>
        ))
      )}
    </nav>
  )
}

/** A console page: the list beside it on a desktop; on a phone, the way back to the list (or, from an app, to Apps). */
export function ConsoleFrame({ children }: { children: ReactNode }) {
  const path = usePath()
  const fromApp = path === "/apps/app"
  // A usage row's own page goes back to Usage, on a desktop too: the list beside it marks only Usage.
  const fromUsage = path === "/usage/view"
  return (
    <div className="grid gap-x-10 md:grid-cols-[14rem_minmax(0,1fr)]">
      <SideList />
      <div className="grid max-w-3xl min-w-0 content-start gap-4">
        <BackLink
          href={fromUsage ? "/usage/" : fromApp ? "/apps/" : CONSOLE_HOME}
          className={cn("-mb-3", !fromUsage && "md:hidden")}
        >
          {fromUsage ? "Usage" : fromApp ? "Apps" : "Console"}
        </BackLink>
        {children}
      </div>
    </div>
  )
}

/** The console's first page on a phone: its pages, grouped, with search. A desktop has them beside Status instead. */
export function ConsoleHome() {
  const wide = useWide()
  const router = useRouter()
  const [query, setQuery] = useState("")
  useEffect(() => {
    if (wide) router.replace("/status/")
  }, [wide, router])
  if (wide) return null
  const groups = findPages(query)
  return (
    <div className="grid max-w-3xl content-start gap-4">
      <BackLink href="/" className="-mb-3">
        Apps
      </BackLink>
      <PageTitle>Console</PageTitle>
      <Find query={query} onQuery={setQuery} />
      {groups.length === 0 ? (
        <NoMatch />
      ) : (
        groups.map((group) => (
          <ul key={group[0].href} className="overflow-hidden rounded-xl border bg-card">
            {group.map((page) => {
              const Icon = ICONS[page.href]
              return (
                <li key={page.href} className="border-t first:border-t-0">
                  <Link href={page.href} prefetch={false} className="flex min-h-12 items-center gap-3 px-4 hover:bg-muted">
                    <Icon aria-hidden className="size-5 shrink-0 text-muted-foreground" />
                    {page.label}
                    <span className="ml-auto flex items-center gap-2">
                      <StatusCount page={page} />
                      <ChevronRight aria-hidden className="size-4 shrink-0 text-muted-foreground/60" />
                    </span>
                  </Link>
                </li>
              )
            })}
          </ul>
        ))
      )}
    </div>
  )
}
