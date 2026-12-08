"use client"

import { useSession } from "@/components/session"
import { UsageDetail } from "@/components/usage"

/** One app's, who's or model's use: /usage/view/?app=<app>, ?who=<who> or ?model=<model>. */
export default function UsageViewPage() {
  const session = useSession()
  return <UsageDetail me={session.id} />
}
