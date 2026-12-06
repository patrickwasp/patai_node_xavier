"use client"

// Behind the sign-in form: flat rings that fade up and down (lib/pond.ts). It's loaded after the form is up and fades in
// over it, so signing in never waits for it, and the page is plain where WebGL isn't there. A still frame with motion
// reduced. `sent` counts the presses of Sign in, each brightening the rings for a moment.
import { useEffect, useRef, useState, useSyncExternalStore } from "react"

import type { Pond } from "@/lib/pond"
import { cn } from "@/lib/utils"

const REDUCED = "(prefers-reduced-motion: reduce)"

function useReducedMotion(): boolean {
  return useSyncExternalStore(
    (changed) => {
      const media = window.matchMedia(REDUCED)
      media.addEventListener("change", changed)
      return () => media.removeEventListener("change", changed)
    },
    () => window.matchMedia(REDUCED).matches,
    () => false
  )
}

export function SignInBackdrop({ sent }: { sent: number }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const pond = useRef<Pond | null>(null)
  const reduced = useReducedMotion()
  const still = useRef(reduced)
  still.current = reduced
  const [shown, setShown] = useState(false)

  useEffect(() => {
    let gone = false
    import("@/lib/pond")
      .then(({ pond: start }) => {
        if (gone || !canvas.current) return
        pond.current = start(canvas.current, still.current)
        if (pond.current) setShown(true)
      })
      .catch(() => {})
    return () => {
      gone = true
      pond.current?.stop()
      pond.current = null
    }
  }, [])

  useEffect(() => {
    pond.current?.still(reduced)
  }, [reduced])

  useEffect(() => {
    if (sent > 0) pond.current?.sent()
  }, [sent])

  return (
    <canvas
      ref={canvas}
      aria-hidden
      className={cn(
        "pointer-events-none fixed inset-0 -z-10 size-full opacity-0 transition-opacity duration-700 ease-[cubic-bezier(0.2,0.7,0.1,1)] motion-reduce:transition-none",
        shown && "opacity-100"
      )}
    />
  )
}
