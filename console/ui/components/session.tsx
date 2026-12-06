"use client"

import { createContext, type ReactNode, useCallback, useContext, useEffect, useState } from "react"

import { ErrorNote, Field, Muted, Spinner } from "@/components/common"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { api, plainError, RUN_EVENT, signInPage } from "@/lib/api"
import { field, useSubmit } from "@/lib/hooks"
import type { Session } from "@/lib/types"

type SessionValue = Session & { reload: () => Promise<void>; notNow: boolean }

const SessionContext = createContext<SessionValue | null>(null)

export function useSession(): SessionValue {
  const session = useContext(SessionContext)
  if (session === null) throw new Error("useSession outside the provider")
  return session
}

/** An owner running the node: their password typed in the last 12 hours. */
export const isOwner = (session: Session) => session.role === "owner" && session.runs_node
export const canOperate = isOwner
/** A member, or an owner who chose not to run the node now: their apps and Account only. */
export const isPerson = (session: Session & { notNow?: boolean }) => !isOwner(session) || session.notNow === true

/** Everything past the sign-in. A 401 from here sends the visitor to the node's sign-in page. At the grid an owner who
 * hasn't typed their password lately isn't asked for it: the console is, when they open it. */
export function SessionProvider({ children, grid = false }: { children: ReactNode; grid?: boolean }) {
  const [session, setSession] = useState<Session | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [notNow, setNotNow] = useState(false)

  const load = useCallback(async () => {
    setError(null)
    try {
      const next = await api<Session>("/api/v1/session")
      if (next.must_change_password) {
        window.location.assign(signInPage())
        return
      }
      setSession(next)
    } catch (failure) {
      setError(plainError(failure))
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  // The node said an owner has to type their password again: the 12 hours ran out while a page was open.
  useEffect(() => {
    const again = () => {
      setNotNow(false)
      void load()
    }
    window.addEventListener(RUN_EVENT, again)
    return () => window.removeEventListener(RUN_EVENT, again)
  }, [load])

  if (session === null) {
    return (
      <main className="mx-auto grid min-h-svh max-w-sm content-center gap-3 px-4">
        {error ? (
          <>
            <ErrorNote>{error}</ErrorNote>
            <Button variant="outline" onClick={load}>
              Try again
            </Button>
          </>
        ) : (
          <div role="status" className="flex justify-center">
            <Spinner />
            <span className="sr-only">Loading</span>
          </div>
        )}
      </main>
    )
  }

  if (session.role === "owner" && !session.runs_node && !notNow && !grid) {
    return <RunNode name={session.display_name || session.username} onDone={load} onNotNow={() => setNotNow(true)} />
  }

  const asPerson = notNow || (grid && !session.runs_node)
  return <SessionContext.Provider value={{ ...session, reload: load, notNow: asPerson }}>{children}</SessionContext.Provider>
}

/** An owner signed in without typing their password lately, as in an app yesterday, types it to run the node. */
function RunNode({ name, onDone, onNotNow }: { name: string; onDone: () => Promise<void>; onNotNow: () => void }) {
  const { busy, error, onSubmit } = useSubmit(async (form) => {
    await api("/api/v1/session/run", { method: "POST", body: { password: field(form, "password") } })
    await onDone()
  })
  return (
    <main className="mx-auto grid min-h-svh w-full max-w-sm content-center gap-4 px-4">
      <h1 className="text-center text-xl font-semibold">Run the node</h1>
      <Card>
        <CardContent>
          <form onSubmit={onSubmit} className="grid gap-4">
            <Muted>{name}, type your password.</Muted>
            <Field label="Password" name="password" type="password" autoComplete="current-password" required autoFocus />
            <ErrorNote>{error}</ErrorNote>
            <Button type="submit" size="lg" disabled={busy}>
              {busy ? "Checking…" : "Continue"}
            </Button>
          </form>
        </CardContent>
      </Card>
      <Button variant="ghost" onClick={onNotNow}>
        My apps and account
      </Button>
    </main>
  )
}
