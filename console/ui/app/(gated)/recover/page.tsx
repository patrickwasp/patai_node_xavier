"use client"

import { useEffect } from "react"

import { Spinner } from "@/components/common"

/** A recovery code is used on the node's sign-in page. */
export default function RecoverPage() {
  useEffect(() => {
    window.location.replace("/_patai/sign-in/?recover=1&next=%2F")
  }, [])
  return (
    <main className="grid min-h-svh place-items-center">
      <Spinner />
    </main>
  )
}
