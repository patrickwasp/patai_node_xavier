"use client"

import { LogsView } from "@/components/logs"

/** The audit trail: a view of the Logs page, at an address of its own. */
export default function AuditPage() {
  return <LogsView view="audit" />
}
