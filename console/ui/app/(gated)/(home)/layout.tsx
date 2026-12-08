import type { ReactNode } from "react"

import { SessionProvider } from "@/components/session"
import { Shell } from "@/components/shell"

/** The node's grid, at its own address: a person's apps, whoever they are. */
export default function HomeLayout({ children }: { children: ReactNode }) {
  return (
    <SessionProvider>
      <Shell>{children}</Shell>
    </SessionProvider>
  )
}
