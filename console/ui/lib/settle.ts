// What the page is waiting for, so it can paint once, finished (patai_docs design/node-ui/plan.md, step 3, "One
// paint"). Every request the console makes goes through track(), and a page shows once none has been in flight for a
// moment: its own first requests, and any its parts start once those are in.

let inFlight = 0
const listeners = new Set<() => void>()

function changed() {
  for (const listener of listeners) listener()
}

/** Counts a request as in flight until it settles. */
export function track<T>(request: Promise<T>): Promise<T> {
  inFlight += 1
  changed()
  return request.finally(() => {
    inFlight -= 1
    changed()
  })
}

export function inFlightNow(): number {
  return inFlight
}

export function onInFlight(listener: () => void): () => void {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

/** How long nothing may be in flight before a page counts as in: longer than a part takes to start its own requests. */
export const QUIET_MS = 80
/** A page that takes longer than this shows anyway, with what it has. */
export const MOST_MS = 4000
/** How much longer a page waits for its images once its requests are in. */
export const IMAGES_MS = 1000
/** After this, the wait says so. */
export const SAY_MS = 1000

/**
 * Resolves once nothing has been in flight for quietMs, or after mostMs whatever happens. It waits for the fonts too,
 * so text doesn't change face after the paint.
 */
export function settled({ quietMs = QUIET_MS, mostMs = MOST_MS, signal }: { quietMs?: number; mostMs?: number; signal?: AbortSignal } = {}): Promise<void> {
  return new Promise((resolve) => {
    let quietTimer: ReturnType<typeof setTimeout> | undefined
    let done = false
    const fonts = typeof document !== "undefined" && document.fonts ? document.fonts.ready.then(() => undefined) : Promise.resolve()
    let fontsIn = false
    const finish = () => {
      if (done) return
      done = true
      clearTimeout(quietTimer)
      clearTimeout(most)
      stop()
      // Images in it, such as an app's icon, are in too, or given a moment more.
      const images = typeof document === "undefined" ? [] : [...document.images].filter((image) => !image.complete)
      if (images.length === 0) return resolve()
      void Promise.race([
        Promise.all(images.map((image) => image.decode().catch(() => undefined))),
        new Promise((give) => setTimeout(give, IMAGES_MS)),
      ]).then(() => resolve())
    }
    const check = () => {
      clearTimeout(quietTimer)
      if (inFlight === 0 && fontsIn) quietTimer = setTimeout(() => inFlight === 0 && finish(), quietMs)
    }
    const stop = onInFlight(check)
    const most = setTimeout(finish, mostMs)
    signal?.addEventListener("abort", () => {
      done = true
      clearTimeout(quietTimer)
      clearTimeout(most)
      stop()
    })
    void fonts.then(() => {
      fontsIn = true
      check()
    })
  })
}
