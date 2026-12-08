"use client"

import type { ReactNode } from "react"
import Link from "next/link"
import { useRouter } from "next/navigation"
import { CircleUser, LogOut, Settings2 } from "lucide-react"

import { ConsoleFrame, consoleEntry } from "@/components/console-nav"
import { useIdentity } from "@/components/gate"
import { NeedsBadge, NeedsProvider, useNeeds } from "@/components/needs"
import { NetworkTrialBanner, NetworkWatch } from "@/components/network"
import { Settled, useWaiting } from "@/components/settled"
import { isOwner, useSession } from "@/components/session"
import { Button, buttonVariants } from "@/components/ui/button"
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
import { CONSOLE_HOME, inConsole } from "@/lib/console"
import { usePath } from "@/lib/hooks"
import { roleLabel } from "@/lib/labels"

// The bar (patai_docs design/node-ui/plan.md, step 4, layout 2): the node's name, which goes to the grid, and the person
// menu. Nothing else while all is well. An owner's menu has Console, which opens on Status; when something needs them,
// a count on the person button and on Console. There's no bottom bar.

function AccountMenu() {
  const router = useRouter()
  const session = useSession()
  const needs = useNeeds()

  async function signOut() {
    await api("/api/v1/session", { method: "DELETE" }).catch(() => {})
    window.location.assign("/_patai/sign-in/?next=%2F")
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="ghost" size="sm" className="max-w-48" />}>
        <CircleUser aria-hidden />
        <span className="truncate">{session.display_name || session.username}</span>
        {needs > 0 && <NeedsBadge count={needs} />}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-52">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{roleLabel(session.role)}</DropdownMenuLabel>
          <DropdownMenuItem onClick={() => router.push("/account/")}>
            <CircleUser aria-hidden />
            Account
          </DropdownMenuItem>
          {session.role === "owner" && (
            <DropdownMenuItem onClick={() => router.push(consoleEntry())}>
              <Settings2 aria-hidden />
              Console
              {needs > 0 && <NeedsBadge count={needs} className="ml-auto" />}
            </DropdownMenuItem>
          )}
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

/** A member at one of the console's addresses. */
function OwnersOnly() {
  return (
    <div className="grid justify-items-start gap-4 py-6">
      <h1 className="text-xl font-semibold">Only owners can open this page.</h1>
      <Link href="/" prefetch={false} className={buttonVariants()}>
        Your apps
      </Link>
    </div>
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
  const owner = isOwner(session)

  // A member at one of the console's addresses is told it's for owners.
  let page: ReactNode = children
  if (inConsole(path) && !owner) page = <OwnersOnly />
  else if (inConsole(path) && path !== CONSOLE_HOME.slice(0, -1)) page = <ConsoleFrame>{children}</ConsoleFrame>
  else page = <div className="grid max-w-3xl content-start gap-4">{children}</div>

  return (
    <NeedsProvider owner={owner} release={identity.release}>
      <div className="min-h-svh pb-[calc(2rem+env(safe-area-inset-bottom))]">
        <header className="sticky top-0 z-30 border-b bg-background pt-[env(safe-area-inset-top)]">
          <div className="mx-auto flex h-14 max-w-6xl items-center gap-6 px-4">
            <Link href="/" prefetch={false} className="min-w-0 truncate font-mono text-sm font-medium">
              {identity.name}
            </Link>
            <Waiting />
            <AccountMenu />
          </div>
        </header>

        <main className="mx-auto grid max-w-6xl gap-4 px-4 py-4 md:py-6">
          {/* Each page shows once its first requests are in (one paint). */}
          <Settled at={path}>
            {owner ? (
              // One look at the network for the banner and System's ports.
              <NetworkWatch>
                <NetworkTrialBanner />
                {page}
              </NetworkWatch>
            ) : (
              page
            )}
          </Settled>
        </main>
      </div>
    </NeedsProvider>
  )
}
