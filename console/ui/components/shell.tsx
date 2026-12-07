"use client"

import { type ReactNode, useEffect } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { Activity, ArrowDownToLine, Boxes, CircleUser, DatabaseBackup, KeyRound, LayoutGrid, LogOut, ScrollText, Server, Users } from "lucide-react"

import { useIdentity } from "@/components/gate"
import { NetworkTrialBanner, NetworkWatch } from "@/components/network"
import { Settled, useWaiting } from "@/components/settled"
import { isOwner, isPerson, useSession } from "@/components/session"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { api } from "@/lib/api"
import { usePath } from "@/lib/hooks"
import { roleLabel } from "@/lib/labels"
import { cn } from "@/lib/utils"

// An owner running the node has these. A member, or an owner who chose not to now, has their apps and Account.
const PAGES = [
  { href: "/status/", label: "Status", icon: Activity },
  { href: "/apps/", label: "Apps", icon: Boxes },
  { href: "/people/", label: "People", icon: Users },
  { href: "/updates/", label: "Updates", icon: ArrowDownToLine },
  { href: "/system/", label: "System", icon: Server },
  { href: "/access/", label: "Access", icon: KeyRound },
  { href: "/backups/", label: "Backups", icon: DatabaseBackup },
  // The audit trail is a view of it, at /audit/ too.
  { href: "/logs/", label: "Logs", icon: ScrollText, also: "/audit" },
]

const PERSON_PAGES = [
  { href: "/", label: "Apps", icon: LayoutGrid, also: undefined },
  { href: "/account/", label: "Account", icon: CircleUser, also: undefined },
]

// An owner at the grid without having typed their password lately also has the console, which asks for it.
const OWNER_PERSON_PAGES = [...PERSON_PAGES, { href: "/status/", label: "Console", icon: Server, also: undefined }]

function AccountMenu() {
  const router = useRouter()
  const session = useSession()

  async function signOut() {
    await api("/api/v1/session", { method: "DELETE" }).catch(() => {})
    window.location.assign("/_patai/sign-in/?next=%2F")
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="sm" className="max-w-40" />}>
        <CircleUser aria-hidden />
        <span className="truncate">{session.display_name || session.username}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-52">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{roleLabel(session.role)}</DropdownMenuLabel>
          <DropdownMenuItem onClick={() => router.push("/account/")}>
            <CircleUser aria-hidden />
            Account
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem onClick={signOut}>
          <LogOut aria-hidden />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** Where the bar says a page is taking a while to load: drawn in the bar's free space beside the menu, taking none of
 * it, so nothing moves when it shows. */
function Waiting() {
  const waiting = useWaiting()
  return (
    <span className="relative ml-auto h-full w-0">
      <span
        aria-live="polite"
        className="pointer-events-none absolute top-1/2 right-2 -translate-y-1/2 text-sm whitespace-nowrap text-muted-foreground"
      >
        {waiting ? "Loading" : ""}
      </span>
    </span>
  )
}

export function Shell({ children }: { children: ReactNode }) {
  const path = usePath()
  const session = useSession()
  const { identity } = useIdentity()
  const pages = !isPerson(session) ? PAGES : session.role === "owner" ? OWNER_PERSON_PAGES : PERSON_PAGES
  const router = useRouter()
  const elsewhere = isPerson(session) && path !== "/" && path !== "/account"
  // A member has their apps and Account; the node's pages aren't for them.
  useEffect(() => {
    if (elsewhere) router.replace("/")
  }, [elsewhere, router])
  const isCurrent = (href: string) =>
    href === "/"
      ? path === "/"
      : path === href.slice(0, -1) || pages.some((page) => page.href === href && page.also === path)

  return (
    <div className="min-h-svh pb-[calc(4.5rem+env(safe-area-inset-bottom))] md:pb-8">
      <header className="sticky top-0 z-30 border-b bg-background pt-[env(safe-area-inset-top)]">
        <div className="mx-auto flex h-14 max-w-4xl items-center gap-6 px-4">
          <Link href="/" className="min-w-0 truncate font-mono text-sm font-medium">
            {identity.name}
          </Link>
          <nav aria-label="Pages" className="hidden items-center gap-1 md:flex">
            {pages.map((page) => (
              <Link
                key={page.href}
                href={page.href}
                prefetch={false}
                aria-current={isCurrent(page.href) ? "page" : undefined}
                className={cn(
                  "rounded-md px-3 py-2 text-sm text-muted-foreground hover:bg-muted hover:text-foreground",
                  isCurrent(page.href) && "bg-muted font-medium text-foreground"
                )}
              >
                {page.label}
              </Link>
            ))}
          </nav>
          <Waiting />
          <AccountMenu />
        </div>
      </header>

      <main className="mx-auto grid max-w-4xl gap-4 px-4 py-4 md:py-6">
        {/* Each page shows once its first requests are in (one paint). */}
        <Settled at={path}>
          {isOwner(session) && !session.notNow ? (
            // One look at the network for the banner and System's ports.
            <NetworkWatch>
              <NetworkTrialBanner />
              {children}
            </NetworkWatch>
          ) : elsewhere ? null : children}
        </Settled>
      </main>

      <nav
        aria-label="Pages"
        className="fixed inset-x-0 bottom-0 z-30 border-t bg-card pb-[env(safe-area-inset-bottom)] md:hidden"
      >
        <ul className="flex">
          {pages.map((page) => (
            <li key={page.href} className="min-w-0 flex-1">
              <Link
                href={page.href}
                prefetch={false}
                aria-current={isCurrent(page.href) ? "page" : undefined}
                className={cn(
                  "relative flex h-14 flex-col items-center justify-center gap-0.5 text-[0.6875rem] text-muted-foreground",
                  isCurrent(page.href) && "font-medium text-foreground"
                )}
              >
                {isCurrent(page.href) && (
                  <span aria-hidden className="absolute inset-x-3 top-0 h-0.5 rounded-b bg-primary" />
                )}
                <page.icon aria-hidden className="size-5" />
                {page.label}
              </Link>
            </li>
          ))}
        </ul>
      </nav>
    </div>
  )
}
