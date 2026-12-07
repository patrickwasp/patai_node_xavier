"use client"

import type { ReactNode } from "react"
import Link from "next/link"
import { Boxes, CircleUser, Server } from "lucide-react"

import { ErrorNote, Muted, Spinner } from "@/components/common"
import { atPort } from "@/lib/browser"
import { useLoad } from "@/lib/hooks"
import type { AppRef, Me } from "@/lib/types"

// The node's grid (patai_docs notes/app-sign-in.md, 6): at its own address, each person's apps that are on, each with
// its icon and title from its manifest, then Account, and for owners the console. A press opens an app at its own
// address, a port of the name this page was reached by, in a tab of its own; the node's own pages stay in this one.

/** Where an app's pages are, at the name this page was reached by. */
export function appURL(app: AppRef): string {
  return atPort(app.port ?? "")
}

function Tile({ href, title, children, own }: { href: string; title: string; children: ReactNode; own?: boolean }) {
  const inner = (
    <>
      <span className="grid size-16 place-items-center overflow-hidden rounded-[15px] border bg-card">{children}</span>
      <span className="max-w-full truncate text-sm">{title}</span>
    </>
  )
  const className = "grid justify-items-center gap-2 rounded-lg p-2 hover:bg-muted focus-visible:bg-muted"
  return (
    <li>
      {own ? (
        <Link href={href} prefetch={false} className={className}>
          {inner}
        </Link>
      ) : (
        <a href={href} target="_blank" rel="noopener" className={className}>
          {inner}
        </a>
      )}
    </li>
  )
}

export function Grid() {
  const me = useLoad<Me>("/_patai/api/me")
  if (me.error) return <ErrorNote>{me.error}</ErrorNote>
  if (!me.data) {
    return (
      <div role="status" className="flex justify-center py-12">
        <Spinner />
        <span className="sr-only">Loading</span>
      </div>
    )
  }
  const owner = me.data.person.role === "owner"
  const mine = me.data.apps.filter((app) => app.port && app.on && (owner || me.data!.person.apps.includes(app.name)))
  return (
    <>
      <h1 className="sr-only">Apps</h1>
      <ul className="grid grid-cols-[repeat(auto-fill,minmax(6rem,1fr))] gap-2 py-2">
        {mine.map((app) => (
          <Tile key={app.name} href={appURL(app)} title={app.title}>
            {app.icon ? (
              <img src={app.icon} alt="" width={64} height={64} className="size-16" />
            ) : (
              <Boxes aria-hidden className="size-7 text-muted-foreground" />
            )}
          </Tile>
        ))}
        <Tile href="/account/" title="Account" own>
          <CircleUser aria-hidden className="size-7 text-muted-foreground" />
        </Tile>
        {owner && (
          <Tile href="/status/" title="Console" own>
            <Server aria-hidden className="size-7 text-muted-foreground" />
          </Tile>
        )}
      </ul>
      {mine.length === 0 && <Muted>{owner ? "No apps on." : "No apps yet. Ask an owner."}</Muted>}
    </>
  )
}
