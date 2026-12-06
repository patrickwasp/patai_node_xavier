import type { ReactNode } from "react"

import { SessionProvider } from "@/components/session"
import { Shell } from "@/components/shell"

/** The node's grid, at its own address: a person's apps, whoever they are, with no password to type again first. */
export default function HomeLayout({ children }: { children: ReactNode }) {
  return (
    <SessionProvider grid>
      <Shell>{children}</Shell>
    </SessionProvider>
  )
}
