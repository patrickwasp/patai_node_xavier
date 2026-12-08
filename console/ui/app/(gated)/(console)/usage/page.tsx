"use client"

import { PageTitle } from "@/components/common"
import { useSession } from "@/components/session"
import { UsageOverview } from "@/components/usage"

export default function UsagePage() {
  const session = useSession()
  return (
    <>
      <PageTitle>Usage</PageTitle>
      <UsageOverview me={session.id} />
    </>
  )
}
