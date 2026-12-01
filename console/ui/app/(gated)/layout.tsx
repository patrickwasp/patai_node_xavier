import type { ReactNode } from "react"

import { Gate } from "@/components/gate"

/** The console's own pages, which ask the unit what it is first. The sign-in page is outside: it's on every origin. */
export default function GatedLayout({ children }: { children: ReactNode }) {
  return <Gate>{children}</Gate>
}
