"use client"

import { type FormEvent, useEffect, useState } from "react"
import { Fingerprint } from "lucide-react"

import { ErrorNote, Field, Muted, Notice, Spinner } from "@/components/common"
import { CodeList, SavedThem } from "@/components/recovery-codes"
import { Settled } from "@/components/settled"
import { SignInBackdrop } from "@/components/sign-in-backdrop"
import { AuthenticatorSteps, CodeField, type Started } from "@/components/two-step"
import { Button } from "@/components/ui/button"
import { Wordmark } from "@/components/wordmark"
import { track } from "@/lib/settle"
import { afterCodes, afterSignIn, asksForCode, type SecondStep, type SignedIn } from "@/lib/sign-in-steps"
import { cancelled, passkeysHere, signWithPasskey } from "@/lib/webauthn"

// The node's one sign-in page (patai_docs notes/app-sign-in.md, decision 13), at /_patai/sign-in/ on the node's own
// address, the same for every app, as "Sign in with Google" is: an app sends a signed-out browser here with ?app= and
// ?next=, and it goes back there once the person has signed in. It says which app asked, by its manifest's title, and
// nothing else of the app's. It talks only to /_patai/api/, and the node says where it may go afterwards (continue).
// Its look is patai's, as Patrick approved it on Chat's page: the form over Breathe's rings.
//
// Two-step sign-in (patai_docs notes/two-step.md, layout 1 of the mocks): after the password, the authenticator's code
// or a recovery code in its place; where owners require it, setting it up before anything else; and at a name passkeys
// work at (never .local), "Sign in with a passkey" under the password. A forgotten password: a recovery code and a new
// one, then, where the authenticator is on, its code or a second recovery code.

type Step =
  | "loading"
  | "sign-in"
  | "recover"
  | "recover-code"
  | "recover-second"
  | "choose"
  | "codes"
  | "code"
  | "code-recovery"
  | "setup"
  | "setup-codes"

/** What a recovery is waiting on a second code for. */
type Recovering = { username: string; code: string; password: string }

class Refused extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly retryAfter = 0
  ) {
    super(code)
  }
}

/** A request to the node's sign-in API, counted for the page gate (lib/settle.ts). */
function call<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  return track(send<T>(path, method, body))
}

async function send<T>(path: string, method: string, body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/_patai/api/${path}`, {
      method,
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: "same-origin",
      cache: "no-store",
    })
  } catch {
    throw new Refused(0, "unreachable")
  }
  if (response.status === 204) return undefined as T
  const data = await response.json().catch(() => ({}))
  if (!response.ok) {
    throw new Refused(
      response.status,
      typeof data.code === "string" ? data.code : "unknown",
      Number(response.headers.get("Retry-After")) || 0
    )
  }
  return data as T
}

/** A wait in words: seconds under a minute, then minutes. */
const minutes = (seconds: number) => (seconds < 60 ? `${Math.max(1, seconds)}\u00a0s` : `${Math.ceil(seconds / 60)}\u00a0min`)

function words(failure: unknown, step: Step): string {
  if (!(failure instanceof Refused)) return cancelled(failure) ? "" : "Not possible now."
  const code = ["code", "code-recovery", "setup", "recover-code", "recover-second"].includes(step)
  switch (failure.code) {
    case "bad-login":
      return "Wrong name or password."
    case "throttled":
      if (code) return `Too many wrong codes. Try again in ${minutes(failure.retryAfter)}.`
      return "Too many tries. Wait, then try again."
    case "bad-code":
      // The fifth wrong code in a row starts a wait.
      if (code && failure.retryAfter) return `Too many wrong codes. Try again in ${minutes(failure.retryAfter)}.`
      return code ? "Wrong code." : "Wrong name or code."
    case "expired":
      return "Sign in again."
    case "bad-passkey":
      return "That passkey isn't for this node."
    case "weak-password":
      return "At least 10 characters."
    case "bad-password":
      return "That isn't your password."
    case "unreachable":
      return "The node isn't answering."
    case "mismatch":
      return "The two don't match."
    default:
      return "Not possible now."
  }
}

export default function SignInPage() {
  const [step, setStep] = useState<Step>("loading")
  const [node, setNode] = useState("")
  const [app, setApp] = useState<string | null>(null)
  const [next, setNext] = useState("/")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [typed, setTyped] = useState("")
  const [codes, setCodes] = useState<string[]>([])
  const [then, setThen] = useState<"choose" | "setup" | "leave">("leave")
  const [sent, setSent] = useState(0)
  // The second step: its ticket, whether the node wants the next code while it finds the time, wrong codes since the
  // last sign-in, and until when a wait lasts.
  const [ticket, setTicket] = useState("")
  const [nextCode, setNextCode] = useState(false)
  const [wrong, setWrong] = useState(0)
  const [waitUntil, setWaitUntil] = useState(0)
  const [started, setStarted] = useState<Started | null>(null)
  const [passkeys, setPasskeys] = useState(false)
  const [recovering, setRecovering] = useState<Recovering | null>(null)

  useEffect(() => {
    setPasskeys(passkeysHere())
    const query = new URLSearchParams(window.location.search)
    const asked = new URLSearchParams()
    for (const key of ["app", "next"]) {
      const value = query.get(key)
      if (value) asked.set(key, value)
    }
    call<{ name: string }>("health")
      .then((health) => {
        setNode(health.name)
        document.title = `Sign in · ${health.name}`
      })
      .catch(() => {})
    const start = async () => {
      // Where to go afterwards is the node's to say: an app's pages at this name, or a page here.
      const target = await call<{ app: string | null; next: string }>(`continue?${asked}`).catch(() => ({ app: null, next: "/" }))
      setApp(target.app)
      setNext(target.next)
      if (query.get("switch") === "1") await call("sign-out", "POST", {}).catch(() => {})
      try {
        const me = await call<SignedIn>("me")
        if (me.must_change_password) {
          setStep("choose")
          return
        }
        // An upstream app asked for the password again (prompt=login, oidc.go): the form, even signed in.
        if (query.get("again") === "1") {
          setStep("sign-in")
          return
        }
        if (me.two_step_setup) {
          await startSetup("")
          return
        }
        window.location.replace(target.next)
      } catch {
        setStep(query.get("recover") === "1" ? "recover" : "sign-in")
      }
    }
    void start()
  }, [])

  // A wait for wrong codes ends by itself.
  useEffect(() => {
    if (!waitUntil) return
    const timer = setTimeout(() => {
      setWaitUntil(0)
      setError(null)
    }, Math.max(0, waitUntil - Date.now()))
    return () => clearTimeout(timer)
  }, [waitUntil])

  const leave = () => window.location.replace(next)

  /**
   * Setting up an authenticator, as owners require: a new key, shown with the page. Right after the sign-in that asked
   * for it the node needs nothing more; later it takes the password, and without one the person signs in again.
   */
  async function startSetup(password: string) {
    try {
      setStarted(await call<Started>("two-step/authenticator", "POST", password ? { current_password: password } : {}))
      setStep("setup")
    } catch (failure) {
      if (!(failure instanceof Refused && failure.code === "password-needed")) throw failure
      await call("sign-out", "POST", {}).catch(() => {})
      setStep("sign-in")
    }
  }

  const go = async (where: "choose" | "setup" | "leave", password: string) => {
    if (where === "choose") setStep("choose")
    else if (where === "setup") await startSetup(password)
    else leave()
  }

  // An owner's codes come before choosing a password (lib/sign-in-steps.ts): the node gives them only now.
  const after = async (result: SignedIn, password: string) => {
    if (password) setTyped(password)
    const where = afterSignIn(result)
    if (where === "codes") {
      setCodes(result.recovery_codes ?? [])
      setThen(afterCodes(result))
      setStep("codes")
      return
    }
    await go(where, password)
  }

  /** A recovery: a new password and a session, or the authenticator's code (or a second recovery code) first. */
  const recover = async (asked: Recovering, second?: { authenticator_code: string } | { second_code: string }) => {
    try {
      const result = await call<SignedIn>("recover", "POST", { ...asked, ...second })
      setRecovering(null)
      setWrong(0)
      await after(result, asked.password)
    } catch (failure) {
      if (!(failure instanceof Refused && failure.code === "second-step")) throw failure
      setRecovering(asked)
      setStep("recover-code")
    }
  }

  /** A password's answer: a session, or the code's step. */
  const answered = async (result: SignedIn | SecondStep, password: string) => {
    if (asksForCode(result)) {
      setTyped(password)
      setTicket(result.ticket)
      setWrong(result.wrong_codes ?? 0)
      setNextCode(false)
      setStep("code")
      return
    }
    await after(result, password)
  }

  const submit = (action: (form: FormData) => Promise<void>) => async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const form = event.currentTarget
    setBusy(true)
    setError(null)
    try {
      await action(new FormData(form))
    } catch (failure) {
      if (failure instanceof Refused && failure.code === "expired") {
        setStep("sign-in")
      }
      if (failure instanceof Refused && failure.retryAfter && (failure.code === "throttled" || failure.code === "bad-code")) {
        setWaitUntil(Date.now() + failure.retryAfter * 1000)
      }
      if (failure instanceof Refused && failure.code === "bad-code") form.reset()
      setError(words(failure, step) || null)
    } finally {
      setBusy(false)
    }
  }

  const value = (form: FormData, name: string) => String(form.get(name) ?? "")

  async function withPasskey() {
    setBusy(true)
    setError(null)
    try {
      const begun = await call<{ ticket: string; options: { publicKey: unknown } }>("passkey/options", "POST", {})
      const credential = await signWithPasskey(begun.options)
      const result = await call<SignedIn>("passkey", "POST", { ticket: begun.ticket, credential })
      await after(result, "")
    } catch (failure) {
      setError(words(failure, step) || null)
    } finally {
      setBusy(false)
    }
  }

  const titles: Record<Step, string> = {
    loading: `Sign in to ${node || "this node"}`,
    "sign-in": `Sign in to ${node || "this node"}`,
    recover: "Use a recovery code",
    "recover-code": "Enter your code",
    "recover-second": "Use another recovery code",
    choose: "Choose a password",
    codes: "Save your recovery codes",
    code: nextCode ? "Type the next code" : "Enter your code",
    "code-recovery": "Use a recovery code",
    setup: "Set up two-step sign-in",
    "setup-codes": "Save your recovery codes",
  }
  const subs: Partial<Record<Step, string>> = {
    code: nextCode ? "The node is setting its clock. Type the code your app shows next." : "From your authenticator app.",
    "recover-code": "From your authenticator app.",
    "recover-second": "Without your authenticator, a second code.",
    "code-recovery": "Each code works once.",
    setup: `Owners require it on ${node || "this node"}.`,
    "setup-codes": "Shown once. Each one stands in for your password or a code, once.",
  }
  const sub = app && (step === "sign-in" || step === "loading") ? `to continue to ${app}` : subs[step]
  const link = "text-center text-sm text-muted-foreground underline underline-offset-3"
  const waiting = waitUntil > 0
  const switchTo = (to: Step) => () => {
    setError(null)
    setStep(to)
  }

  // The form on patai's surface, over the canvas and its rings. It shows once the node has said who's signed in, so the
  // first paint is the form, whole (one paint).
  return (
    <Settled at="sign-in" whole>
      <main className="relative isolate flex min-h-svh items-center justify-center bg-(--canvas) p-4 text-foreground">
        <SignInBackdrop sent={sent} />
        <div className="flex w-full max-w-sm flex-col gap-4">
          <div className="flex flex-col gap-5 rounded-[12px] border border-(--hairline) bg-(--surface) p-6 shadow-[0_12px_32px_-16px_rgb(0_0_0/0.12)] sm:p-8 dark:shadow-none">
            <header className="grid gap-3">
              <h1 className="mb-1">
                <Wordmark className="h-6 w-auto" />
              </h1>
              <div className="grid gap-0.5">
                <p className="font-medium">{titles[step]}</p>
                {sub && <p className="text-sm text-muted-foreground">{sub}</p>}
              </div>
            </header>

            {step === "loading" && (
              <div role="status" className="flex justify-center py-4">
                <Spinner />
                <span className="sr-only">Loading</span>
              </div>
            )}

            {step === "sign-in" && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  setSent((count) => count + 1)
                  const password = value(form, "password")
                  const result = await call<SignedIn | SecondStep>("sign-in", "POST", { username: value(form, "username"), password })
                  await answered(result, password)
                })}
              >
                <Field label="Username" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required />
                <Field label="Password" name="password" type="password" autoComplete="current-password" required />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy} className="rounded-full">
                  {busy ? "Signing in…" : "Sign in"}
                </Button>
                {passkeys && (
                  <>
                    <div className="-my-1 flex items-center gap-2.5 text-xs text-muted-foreground before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border">
                      or
                    </div>
                    <Button type="button" size="lg" variant="outline" disabled={busy} className="rounded-full" onClick={withPasskey}>
                      <Fingerprint aria-hidden />
                      Sign in with a passkey
                    </Button>
                  </>
                )}
                <Muted>Forgot your password? Use a recovery code, or ask an owner.</Muted>
              </form>
            )}

            {step === "code" && (
              <form
                key={nextCode ? "next" : "code"}
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  const code = value(form, "code")
                  const result = await call<SignedIn | SecondStep>(
                    "sign-in/code",
                    "POST",
                    nextCode ? { ticket, next_code: code } : { ticket, code }
                  )
                  if (asksForCode(result)) {
                    setNextCode(true)
                    return
                  }
                  setWrong(0)
                  await after(result, "")
                })}
              >
                {wrong > 0 && (
                  <Notice level="warn">
                    {wrong === 1 ? "1 wrong code" : `${wrong} wrong codes`} since you last signed in.
                  </Notice>
                )}
                <CodeField invalid={error !== null} />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy || waiting} className="rounded-full">
                  {busy ? "Checking…" : "Continue"}
                </Button>
              </form>
            )}

            {step === "code-recovery" && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  const result = await call<SignedIn>("sign-in/code", "POST", { ticket, recovery_code: value(form, "recovery_code") })
                  setWrong(0)
                  await after(result, "")
                })}
              >
                <Field
                  label="Recovery code"
                  name="recovery_code"
                  autoComplete="one-time-code"
                  autoCapitalize="characters"
                  spellCheck={false}
                  className="font-mono"
                  required
                />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy || waiting} className="rounded-full">
                  {busy ? "Checking…" : "Continue"}
                </Button>
              </form>
            )}

            {step === "setup" && started && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  const out = await call<{ recovery_codes?: string[] }>("two-step/authenticator/confirm", "POST", {
                    code: value(form, "code"),
                  })
                  if (out.recovery_codes?.length) {
                    setCodes(out.recovery_codes)
                    setStep("setup-codes")
                    return
                  }
                  leave()
                })}
              >
                <AuthenticatorSteps started={started} />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy} className="rounded-full">
                  {busy ? "Checking…" : "Continue"}
                </Button>
              </form>
            )}

            {step === "recover" && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
                  await recover({ username: value(form, "username"), code: value(form, "code"), password: value(form, "password") })
                })}
              >
                <Field label="Username" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required />
                <Field label="Recovery code" name="code" autoComplete="one-time-code" autoCapitalize="characters" spellCheck={false} required />
                <Field label="New password" name="password" type="password" autoComplete="new-password" hint="At least 10 characters." minLength={10} required />
                <Field label="New password again" name="again" type="password" autoComplete="new-password" required />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy} className="rounded-full">
                  {busy ? "Working…" : "Set password and sign in"}
                </Button>
                <Muted>
                  No codes left: <code className="font-mono">sudo patai-console reset-owner &lt;username&gt;</code> on the node.
                </Muted>
              </form>
            )}

            {step === "recover-code" && recovering && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  await recover(recovering, { authenticator_code: value(form, "code") })
                })}
              >
                <CodeField invalid={error !== null} />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy || waiting} className="rounded-full">
                  {busy ? "Checking…" : "Set password and sign in"}
                </Button>
              </form>
            )}

            {step === "recover-second" && recovering && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  await recover(recovering, { second_code: value(form, "second_code") })
                })}
              >
                <Field
                  label="Another recovery code"
                  name="second_code"
                  autoComplete="one-time-code"
                  autoCapitalize="characters"
                  spellCheck={false}
                  className="font-mono"
                  required
                />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy || waiting} className="rounded-full">
                  {busy ? "Checking…" : "Set password and sign in"}
                </Button>
              </form>
            )}

            {step === "choose" && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
                  await call("password", "POST", { current: typed || value(form, "current"), password: value(form, "password") })
                  const me = await call<SignedIn>("me")
                  if (me.must_change_password) throw new Refused(400, "unknown")
                  await go(me.two_step_setup ? "setup" : "leave", value(form, "password"))
                })}
              >
                {!typed && <Field label="Password you were given" name="current" type="password" autoComplete="current-password" required />}
                <Field label="New password" name="password" type="password" autoComplete="new-password" hint="At least 10 characters." minLength={10} required />
                <Field label="New password again" name="again" type="password" autoComplete="new-password" required />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy} className="rounded-full">
                  {busy ? "Working…" : "Continue"}
                </Button>
              </form>
            )}

            {step === "codes" && (
              <div className="grid gap-5">
                <Muted>Shown once. Each one stands in for your password or a code, once.</Muted>
                <CodeList codes={codes} name={node || "node"} />
                <SavedThem onDone={() => go(then, typed)} className="rounded-full" />
              </div>
            )}

            {step === "setup-codes" && (
              <div className="grid gap-5">
                <CodeList codes={codes} name={node || "node"} />
                <SavedThem onDone={leave} className="rounded-full" />
              </div>
            )}
          </div>

          {step === "sign-in" && (
            <button type="button" className={link} onClick={switchTo("recover")}>
              Use a recovery code
            </button>
          )}
          {step === "recover" && (
            <button type="button" className={link} onClick={switchTo("sign-in")}>
              Back
            </button>
          )}
          {step === "code" && (
            <button type="button" className={link} onClick={switchTo("code-recovery")}>
              Use a recovery code
            </button>
          )}
          {step === "code-recovery" && (
            <button type="button" className={link} onClick={switchTo("code")}>
              Use your authenticator
            </button>
          )}
          {step === "recover-code" && (
            <button type="button" className={link} onClick={switchTo("recover-second")}>
              Use another recovery code
            </button>
          )}
          {step === "recover-second" && (
            <button type="button" className={link} onClick={switchTo("recover-code")}>
              Use your authenticator
            </button>
          )}
          {step === "setup" && (
            <button
              type="button"
              className={link}
              onClick={async () => {
                await call("sign-out", "POST", {}).catch(() => {})
                setStarted(null)
                switchTo("sign-in")()
              }}
            >
              Sign out
            </button>
          )}
        </div>
      </main>
    </Settled>
  )
}
