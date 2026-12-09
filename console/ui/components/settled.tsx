"use client"

import { createContext, type ReactNode, useContext, useLayoutEffect, useRef, useState, useSyncExternalStore } from "react"

import { Spinner } from "@/components/common"
import { SAY_MS, settled } from "@/lib/settle"

// One paint (patai_docs design/node-ui/plan.md, step 3): what's inside stays hidden until its first requests are in,
// then shows whole, so nothing pops in or moves. Hidden, it still takes no space it won't keep: it's the same page,
// laid out, just not painted. `at` names what's shown, a page's address: when it changes, the new page waits too.

// Whether a Settled around this one is still waiting. One that comes in while it is leaves the wait to it: the requests
// are counted for the whole page, so the outer one shows them all at once.
const Hiding = createContext(false)

let waiting = false
const watchers = new Set<() => void>()
function setWaiting(next: boolean) {
  if (waiting === next) return
  waiting = next
  for (const watcher of watchers) watcher()
}

/** True while a page has waited longer than a second: the bar says "Loading". */
export function useWaiting(): boolean {
  return useSyncExternalStore(
    (watcher) => {
      watchers.add(watcher)
      return () => watchers.delete(watcher)
    },
    () => waiting,
    () => false
  )
}

export function Settled({ at, children, whole = false }: { at: string; children: ReactNode; whole?: boolean }) {
  const outerWaits = useContext(Hiding)
  const [shown, setShown] = useState<string | null>(outerWaits ? at : null)
  const [slow, setSlow] = useState(false)
  const showing = useRef(shown)
  showing.current = shown

  // A layout effect, so a new page is hidden before it's ever painted.
  useLayoutEffect(() => {
    // Inside one that's waiting, or already showing this: nothing to wait for here.
    if (outerWaits || showing.current === at) {
      setShown(at)
      return
    }
    const stop = new AbortController()
    setSlow(false)
    const timer = setTimeout(() => {
      setSlow(true)
      if (!whole) setWaiting(true)
    }, SAY_MS)
    void settled({ signal: stop.signal }).then(() => {
      if (stop.signal.aborted) return
      clearTimeout(timer)
      setShown(at)
      setSlow(false)
      if (!whole) setWaiting(false)
    })
    return () => {
      stop.abort()
      clearTimeout(timer)
      if (!whole) setWaiting(false)
    }
  }, [at, whole, outerWaits])

  const visible = shown === at
  return (
    <>
      <div className={visible ? "contents" : "invisible contents"} aria-busy={!visible || undefined}>
        <Hiding.Provider value={!visible || outerWaits}>{children}</Hiding.Provider>
      </div>
      {/* The same words in the same place as the gate's own wait (components/gate.tsx), so the swap doesn't show. */}
      {whole && !visible && slow && (
        <div className="fixed inset-0 grid place-items-center px-4">
          <div role="status" className="flex max-w-sm items-center gap-3 text-sm text-muted-foreground">
            <Spinner />
            Connecting to the node…
          </div>
        </div>
      )}
    </>
  )
}
