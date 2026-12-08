"use client"

import { PageTitle } from "@/components/common"
import { BackLink } from "@/components/console-nav"
import { isOwner, useSession } from "@/components/session"
import { TwoStepPage } from "@/components/two-step"

export default function AccountTwoStepPage() {
  const session = useSession()
  return (
    <>
      <BackLink href="/account/" className="-mb-3">
        Account
      </BackLink>
      <PageTitle hint="A code or a passkey, as well as your password.">Two-step sign-in</PageTitle>
      <TwoStepPage owner={isOwner(session)} />
    </>
  )
}
