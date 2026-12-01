"use client"

import { useEffect } from "react"

import { Spinner } from "@/components/common"

/** The console's old address for signing in: the node's sign-in page, which every app shares, comes back here. */
export default function LoginPage() {
  useEffect(() => {
    window.location.replace("/_patai/sign-in/?next=%2F")
  }, [])
  return (
    <main className="grid min-h-svh place-items-center">
      <Spinner />
    </main>
  )
}
