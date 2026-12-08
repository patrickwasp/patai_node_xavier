"use client"

import { useEffect, useState } from "react"
import { Download } from "lucide-react"

import { CopyButton } from "@/components/common"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Label } from "@/components/ui/label"
import { downloadText } from "@/lib/browser"

// Recovery codes, which the node shows once: an owner's at claim and at an added owner's first sign-in in a browser,
// anyone's when they turn on two-step sign-in, and new ones from Account.

/** The codes, one to a line so none breaks in the middle, and ways to keep them. */
export function CodeList({ codes, name }: { codes: string[]; name: string }) {
  const plain = codes.join("\n")
  const file = [
    `Recovery codes for ${name}`,
    "",
    "Each code works once, in place of your password or a two-step code.",
    "Keep them somewhere safe. The node can't show them again.",
    "",
    plain,
    "",
  ].join("\n")
  return (
    <div className="grid gap-4">
      <ol className="grid gap-y-1 font-mono text-sm whitespace-nowrap select-all">
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ol>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(11rem,1fr))] gap-2">
        <CopyButton text={plain} label="Copy codes" />
        <Button type="button" variant="outline" onClick={() => downloadText(`${name}-recovery-codes.txt`, file)}>
          <Download aria-hidden />
          Download as a file
        </Button>
      </div>
    </div>
  )
}

/** "I've saved these", and Continue once it's ticked. Until then, leaving the page asks first: the codes go with it. */
export function SavedThem({
  onDone,
  className,
  label = "Continue",
}: {
  onDone: () => void | Promise<void>
  className?: string
  label?: string
}) {
  const [saved, setSaved] = useState(false)
  const [leaving, setLeaving] = useState(false)

  useEffect(() => {
    if (saved) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener("beforeunload", warn)
    return () => window.removeEventListener("beforeunload", warn)
  }, [saved])

  return (
    <>
      <Label className="items-center gap-3 rounded-lg border bg-card p-3 leading-snug">
        <Checkbox checked={saved} onCheckedChange={setSaved} />
        I&apos;ve saved these
      </Label>
      <Button
        size="lg"
        className={className}
        disabled={!saved || leaving}
        onClick={async () => {
          setLeaving(true)
          await onDone()
        }}
      >
        {label}
      </Button>
    </>
  )
}
