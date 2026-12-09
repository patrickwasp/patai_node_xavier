import type { ReactNode } from "react"

import { Gate } from "@/components/gate"
import { Settled } from "@/components/settled"

/** The console's own pages, which ask the node what it is first. The sign-in page is outside: it's on every origin.
 * Nothing shows until the node, the session and the first page have answered, so the first paint is the whole page. */
export default function GatedLayout({ children }: { children: ReactNode }) {
  return (
    <Settled at="console" whole>
      <Gate>{children}</Gate>
    </Settled>
  )
}
