"use client"

import { type ReactNode, useMemo, useState } from "react"
import Link from "next/link"
import QRCode from "qrcode"
import { ChevronRight, CircleAlert, CircleCheck, Copy, KeyRound, ShieldCheck, Smartphone, X } from "lucide-react"

import { Choice } from "@/components/choice"
import { ErrorNote, Field } from "@/components/common"
import { CurrentPassword, FormDialog } from "@/components/form-dialog"
import { CodeList, SavedThem } from "@/components/recovery-codes"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { api, FormError, plainError } from "@/lib/api"
import { copyText } from "@/lib/browser"
import { field, useLoad, useSubmit } from "@/lib/hooks"
import type { Passkey, Required, TwoStep } from "@/lib/types"
import { cn } from "@/lib/utils"
import { cancelled, makePasskey } from "@/lib/webauthn"

// Two-step sign-in (patai_docs notes/two-step.md), as Patrick chose it on 2026-12-08: layout 1 of the mocks
// (design/node-ui/tools/twostep-mock). Account has one row, Two-step sign-in, opening its own page with the
// authenticator, recovery codes and passkeys. Removing a passkey asks no password, as an SSH key's doesn't.

// ---- Setting an authenticator up, here and on the sign-in page ----

/** A started authenticator: its key, and the otpauth link apps read from a QR. */
export type Started = { secret: string; uri: string }

/** The key as authenticator apps show it, in fours. */
const grouped = (secret: string) => secret.replace(/(.{4})/g, "$1 ").trim()

/** The link as a QR, drawn at once (no wait, so the page paints whole). */
function Qr({ text }: { text: string }) {
  const path = useMemo(() => {
    const { modules } = QRCode.create(text, { errorCorrectionLevel: "M" })
    let d = ""
    for (let y = 0; y < modules.size; y++)
      for (let x = 0; x < modules.size; x++) if (modules.get(x, y)) d += `M${x + 2} ${y + 2}h1v1h-1z`
    return { d, size: modules.size + 4 }
  }, [text])
  return (
    <svg
      viewBox={`0 0 ${path.size} ${path.size}`}
      role="img"
      aria-label="QR code for your authenticator app"
      shapeRendering="crispEdges"
      className="size-44 rounded-lg border bg-white"
    >
      <path fill="#111" d={path.d} />
    </svg>
  )
}

/** The two steps: add the key to an app (its QR on a computer, a link to the app on a phone, or typed), then a code. */
export function AuthenticatorSteps({ started }: { started: Started }) {
  const [copied, setCopied] = useState(false)
  return (
    <ol className="grid gap-4">
      <li className="grid gap-2.5">
        <span className="text-xs text-muted-foreground md:hidden">1. Add it to your authenticator app.</span>
        <span className="hidden text-xs text-muted-foreground md:block">1. Scan this with your authenticator app.</span>
        <a
          href={started.uri}
          className="inline-flex min-h-10 items-center justify-center gap-2 rounded-lg border bg-card px-3 text-sm font-medium hover:bg-muted md:hidden"
        >
          <Smartphone aria-hidden className="size-4" />
          Add to authenticator
        </a>
        <div className="hidden justify-items-center md:grid">
          <Qr text={started.uri} />
        </div>
        <span className="text-xs text-muted-foreground">Or type this key in it:</span>
        <div className="flex items-center justify-between gap-2 rounded-lg border bg-muted py-1.5 pr-1.5 pl-3">
          <code className="font-mono text-xs [overflow-wrap:anywhere] [word-spacing:2px]">{grouped(started.secret)}</code>
          <Button
            type="button"
            size="icon-sm"
            variant="ghost"
            aria-label={copied ? "Copied" : "Copy the key"}
            onClick={async () => setCopied(await copyText(started.secret))}
          >
            <Copy aria-hidden />
          </Button>
        </div>
      </li>
      <li className="grid gap-2.5">
        <span className="text-xs text-muted-foreground">2. Type the code it shows.</span>
        <CodeField />
      </li>
    </ol>
  )
}

/** A six-digit code, as authenticator apps show it. */
export function CodeField({ name = "code", label = "Code", invalid }: { name?: string; label?: string; invalid?: boolean }) {
  return (
    <Field
      label={label}
      name={name}
      inputMode="numeric"
      autoComplete="one-time-code"
      placeholder="000000"
      maxLength={7}
      pattern="[0-9 ]{6,7}"
      required
      aria-invalid={invalid || undefined}
      className="h-12 text-center font-mono text-xl font-medium tracking-[0.3em]"
    />
  )
}

// ---- Account ----

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** Account's row: Two-step sign-in, On or Off, and its passkeys. */
export function TwoStepRow() {
  const status = useLoad<TwoStep>("/_patai/api/two-step")
  if (status.error) return <ErrorNote>{status.error}</ErrorNote>
  if (!status.data) return null
  const s = status.data
  const word = [s.authenticator ? "On" : "Off", ...(s.passkeys.length ? [plural(s.passkeys.length, "passkey", "passkeys")] : [])].join(" · ")
  return (
    <Link
      href="/account/two-step/"
      prefetch={false}
      className="flex min-h-12 items-center gap-3 rounded-xl border bg-card px-4 py-2 hover:bg-muted"
    >
      <ShieldCheck aria-hidden className="size-5 shrink-0 text-muted-foreground" />
      <span className="font-medium">Two-step sign-in</span>
      <span className="ml-auto text-muted-foreground tabular-nums">{word}</span>
      {s.authenticator?.set_up_again && <CircleAlert aria-label="Set it up again" className="size-4 shrink-0 text-warn-text" />}
      <ChevronRight aria-hidden className="size-4 shrink-0 text-muted-foreground/60" />
    </Link>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <h2 className="px-4 pt-3.5 pb-1.5 font-mono text-[0.75rem] font-medium tracking-[0.16em] text-muted-foreground uppercase">
        {title}
      </h2>
      {children}
    </section>
  )
}

function Line({ icon, title, sub, action }: { icon?: ReactNode; title: ReactNode; sub?: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex min-h-12 items-center gap-3 border-t px-4 py-2.5 first-of-type:border-t-0 [h2+&]:border-t-0">
      {icon}
      <span className="grid min-w-0 flex-1">
        <span>{title}</span>
        {sub && <span className="text-xs text-muted-foreground">{sub}</span>}
      </span>
      {action}
    </div>
  )
}

const day = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short" })
const dayOf = (at: string) => day.format(new Date(at))
const isToday = (at: string) => new Date(at).toDateString() === new Date().toDateString()
const usedWords = (at: string | null) => (at === null ? "never used" : isToday(at) ? "used today" : `used ${dayOf(at)}`)

/** Codes shown once, with "I've saved these" before Done. */
function CodesShown({ title, codes, onDone }: { title: string; codes: string[]; onDone: () => void }) {
  return (
    <Dialog open onOpenChange={() => {}} disablePointerDismissal>
      <DialogContent showCloseButton={false}>
        <div className="grid gap-4">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>Shown once. Each one stands in for your password or a code, once.</DialogDescription>
          </DialogHeader>
          <CodeList codes={codes} name={typeof window === "undefined" ? "node" : window.location.hostname.split(".")[0]} />
          <SavedThem onDone={onDone} label="Done" />
        </div>
      </DialogContent>
    </Dialog>
  )
}

/** Setting up the authenticator from Account: the password, then a new key, turned on with its first code. */
function SetUp({ onClose, onCodes }: { onClose: () => void; onCodes: (codes: string[] | null) => void }) {
  const [started, setStarted] = useState<Started | null>(null)
  const { busy, error, onSubmit } = useSubmit(async (form) => {
    if (!started) {
      setStarted(
        await api<Started>("/_patai/api/two-step/authenticator", {
          method: "POST",
          body: { current_password: field(form, "current_password") },
        })
      )
      return
    }
    const out = await api<{ recovery_codes?: string[] }>("/_patai/api/two-step/authenticator/confirm", {
      method: "POST",
      body: { code: field(form, "code") },
    })
    onCodes(out.recovery_codes ?? null)
  })
  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form key={started ? "steps" : "password"} onSubmit={onSubmit} className="grid gap-4">
          <DialogHeader>
            <DialogTitle>Set up your authenticator</DialogTitle>
          </DialogHeader>
          {started ? <AuthenticatorSteps started={started} /> : <CurrentPassword />}
          <ErrorNote>{error}</ErrorNote>
          <DialogFooter>
            <DialogClose render={<Button type="button" variant="outline" />}>Cancel</DialogClose>
            <Button type="submit" disabled={busy}>
              {busy ? "Working…" : started ? "Turn on" : "Continue"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

type Open = "setup" | "off" | "codes" | "passkey" | null

/** Account › Two-step sign-in: the authenticator, recovery codes and passkeys. */
export function TwoStepPage({ owner }: { owner: boolean }) {
  const status = useLoad<TwoStep>("/_patai/api/two-step")
  const [open, setOpen] = useState<Open>(null)
  const [codes, setCodes] = useState<{ title: string; codes: string[] } | null>(null)
  const [removing, setRemoving] = useState<Passkey | null>(null)
  const [removeError, setRemoveError] = useState<string | null>(null)
  if (status.error) return <ErrorNote>{status.error}</ErrorNote>
  if (!status.data) return null
  const s = status.data
  const reload = status.reload
  const host = typeof window === "undefined" ? "" : window.location.hostname
  const a = s.authenticator

  const authenticator = !a ? (
    <Line
      title="Off"
      sub="A code from an app on your phone, after your password."
      action={
        <Button size="sm" onClick={() => setOpen("setup")}>
          Set up
        </Button>
      }
    />
  ) : a.set_up_again ? (
    <Line
      icon={<CircleAlert aria-hidden className="size-5 shrink-0 text-warn-text" />}
      title="A recovery code stood in for a code."
      sub="Set up your authenticator again."
      action={
        <Button size="sm" onClick={() => setOpen("setup")}>
          Set up again
        </Button>
      }
    />
  ) : (
    <Line
      icon={<CircleCheck aria-hidden className="size-5 shrink-0 text-good-text" />}
      title={`On since ${dayOf(a.since)}`}
      sub={s.required ? "Required by owners." : undefined}
      action={
        <Button size="sm" variant="outline" disabled={s.required} onClick={() => setOpen("off")}>
          Turn off
        </Button>
      }
    />
  )

  const names = s.passkey_names
  const where =
    names.length === 0 ? (
      "Passkeys work at the node's tailnet name or its own domain, once it has one."
    ) : (
      <>
        Passkeys work at{" "}
        {names.map((name, i) => (
          <span key={name}>
            {i > 0 && (i === names.length - 1 ? " and " : ", ")}
            <a href={`https://${name}/account/two-step/`} className="underline underline-offset-4 hover:text-foreground">
              {name}
            </a>
          </span>
        ))}
        , not at .local.
      </>
    )

  return (
    <>
      <Group title="Authenticator">{authenticator}</Group>
      {(a || owner) && s.recovery_codes_left !== undefined && (
        <Group title="Recovery codes">
          <Line
            title={`${s.recovery_codes_left} of 8 left`}
            sub="Each stands in for your password or a code, once."
            action={
              <Button size="sm" variant="outline" onClick={() => setOpen("codes")}>
                New codes
              </Button>
            }
          />
        </Group>
      )}
      <Group title="Passkeys">
        {s.passkeys.map((key) => (
          <Line
            key={key.id}
            icon={<KeyRound aria-hidden className="size-5 shrink-0 text-muted-foreground" />}
            title={key.device || "Passkey"}
            sub={`${key.name} · made ${dayOf(key.created_at)} · ${usedWords(key.used_at)}`}
            action={
              <Button size="icon-sm" variant="ghost" aria-label={`Remove ${key.device || "passkey"}`} onClick={() => setRemoving(key)}>
                <X aria-hidden />
              </Button>
            }
          />
        ))}
        {s.passkeys.length === 0 && <Line title={<span className="text-muted-foreground">None yet.</span>} />}
        {s.passkeys_here ? (
          <div className="border-t px-4 py-3">
            <Button size="sm" variant="outline" onClick={() => setOpen("passkey")}>
              Add a passkey
            </Button>
          </div>
        ) : (
          <p className="border-t px-4 py-3 text-xs text-muted-foreground">{where}</p>
        )}
      </Group>

      {open === "setup" && (
        <SetUp
          onClose={() => setOpen(null)}
          onCodes={async (given) => {
            setOpen(null)
            if (given) setCodes({ title: "Save your recovery codes", codes: given })
            await reload()
          }}
        />
      )}
      <FormDialog
        open={open === "off"}
        onOpenChange={(o) => setOpen(o ? "off" : null)}
        title="Turn off two-step sign-in?"
        description="Your password alone will sign you in."
        submit="Turn off"
        destructive
        action={async (form) => {
          await api("/_patai/api/two-step/authenticator", {
            method: "DELETE",
            body: { current_password: field(form, "current_password") },
          })
          setOpen(null)
          await reload()
        }}
      >
        <CurrentPassword />
      </FormDialog>
      <FormDialog
        open={open === "codes"}
        onOpenChange={(o) => setOpen(o ? "codes" : null)}
        title="New recovery codes?"
        description="Your old codes stop working."
        submit="Continue"
        action={async (form) => {
          const out = await api<{ recovery_codes: string[] }>("/_patai/api/two-step/recovery-codes", {
            method: "POST",
            body: { current_password: field(form, "current_password") },
          })
          setOpen(null)
          setCodes({ title: "Your new recovery codes", codes: out.recovery_codes })
          await reload()
        }}
      >
        <CurrentPassword />
      </FormDialog>
      <FormDialog
        open={open === "passkey"}
        onOpenChange={(o) => setOpen(o ? "passkey" : null)}
        title="Add a passkey"
        description={`For ${host}. Your browser asks for Face ID, a fingerprint or a PIN next.`}
        submit="Continue"
        action={async (form) => {
          const begun = await api<{ ticket: string; options: { publicKey: unknown } }>("/_patai/api/passkeys/options", {
            method: "POST",
            body: { current_password: field(form, "current_password") },
          })
          let credential: unknown
          try {
            credential = await makePasskey(begun.options)
          } catch (failure) {
            throw new FormError(cancelled(failure) ? "Not added." : "This browser couldn't make a passkey.")
          }
          await api("/_patai/api/passkeys", { method: "POST", body: { ticket: begun.ticket, credential } })
          setOpen(null)
          await reload()
        }}
      >
        <CurrentPassword />
      </FormDialog>
      <AlertDialog open={removing !== null} onOpenChange={(o) => !o && setRemoving(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Remove this passkey?</AlertDialogTitle>
            <AlertDialogDescription>
              {removing?.device || "Passkey"}, at {removing?.name}.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <ErrorNote>{removeError}</ErrorNote>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={async (event) => {
                event.preventDefault()
                setRemoveError(null)
                try {
                  await api(`/_patai/api/passkeys/${removing?.id}`, { method: "DELETE" })
                  setRemoving(null)
                  await reload()
                } catch (failure) {
                  setRemoveError(plainError(failure))
                }
              }}
            >
              Remove
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      {codes && <CodesShown title={codes.title} codes={codes.codes} onDone={() => setCodes(null)} />}
    </>
  )
}

// ---- Owners: what's required, on People ----

const REQUIRED: Record<Required, string> = { off: "Off", owners: "Owners", everyone: "Everyone" }

/** People's Two-step sign-in: whom owners require it of. An owner sets up their own first. */
export function RequireTwoStep({ required, mine, onChanged }: { required: Required; mine: boolean; onChanged: () => Promise<void> }) {
  const [open, setOpen] = useState(false)
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <h2 className="px-4 pt-3.5 pb-1.5 font-mono text-[0.75rem] font-medium tracking-[0.16em] text-muted-foreground uppercase">
        Two-step sign-in
      </h2>
      <Line
        title="Required for"
        sub={mine ? undefined : "Set up your own first."}
        action={
          <span className="flex items-center gap-3">
            <span className="text-muted-foreground">{REQUIRED[required]}</span>
            {mine ? (
              <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
                Change
              </Button>
            ) : (
              <Link
                href="/account/two-step/"
                prefetch={false}
                className={cn("inline-flex h-8 items-center rounded-lg bg-primary px-3 text-sm font-medium text-primary-foreground")}
              >
                Set up
              </Link>
            )}
          </span>
        }
      />
      <FormDialog
        open={open}
        onOpenChange={setOpen}
        title="Require two-step sign-in"
        description="Anyone who needs it and hasn't set it up does so at their next page."
        submit="Save"
        action={async (form) => {
          await api("/api/v1/two-step", {
            method: "PUT",
            body: { required: field(form, "required"), current_password: field(form, "current_password") },
          })
          setOpen(false)
          await onChanged()
        }}
      >
        <Choice
          name="required"
          label="Required for"
          defaultValue={required === "off" ? "everyone" : required}
          options={[
            { value: "off", label: "Off", hint: "Each person chooses." },
            { value: "owners", label: "Owners", hint: "Every owner needs it." },
            { value: "everyone", label: "Everyone", hint: "Owners and members." },
          ]}
        />
        <CurrentPassword />
      </FormDialog>
    </section>
  )
}

/** A person's two-step sign-in in a few words, for People. */
export function twoStepWords(two: { authenticator: boolean; passkeys: number } | undefined): string {
  if (!two || (!two.authenticator && two.passkeys === 0)) return "Off"
  return [two.authenticator && "Authenticator", two.passkeys > 0 && plural(two.passkeys, "passkey", "passkeys")]
    .filter(Boolean)
    .join(", ")
}

