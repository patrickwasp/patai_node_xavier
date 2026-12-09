"use client"

import { createContext, type ReactNode, useCallback, useContext, useEffect, useState } from "react"

import { ErrorNote, Spinner } from "@/components/common"
import { Button } from "@/components/ui/button"
import { api, plainError, signInPage } from "@/lib/api"
import type { Session } from "@/lib/types"

type SessionValue = Session & { reload: () => Promise<void> }

const SessionContext = createContext<SessionValue | null>(null)

export function useSession(): SessionValue {
  const session = useContext(SessionContext)
  if (session === null) throw new Error("useSession outside the provider")
  return session
}

/** An owner: the console is theirs, read and run with their session. Only an action that can't be undone asks for the
 * password again (patai_docs design/node-ui/plan.md, The password, for dangerous actions only). */
export const isOwner = (session: Session) => session.role === "owner"

/** Everything past the sign-in. A 401 from here sends the visitor to the node's sign-in page. */
export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(null)
  const [error, setError] = useState<string | null>(null)

  const load = useCallback(async () => {
    setError(null)
    try {
      const next = await api<Session>("/api/v1/session")
      if (next.must_change_password || next.two_step_setup) {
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

  return <SessionContext.Provider value={{ ...session, reload: load }}>{children}</SessionContext.Provider>
}
