"use client"

import { type FormEvent, useEffect, useState } from "react"

import { ErrorNote, Field, Muted, Spinner } from "@/components/common"
import { CodeList, SavedThem } from "@/components/recovery-codes"
import { Settled } from "@/components/settled"
import { SignInBackdrop } from "@/components/sign-in-backdrop"
import { Button } from "@/components/ui/button"
import { Wordmark } from "@/components/wordmark"
import { track } from "@/lib/settle"
import { afterCodes, afterSignIn, type SignedIn } from "@/lib/sign-in-steps"

// The node's one sign-in page (patai_docs notes/app-sign-in.md, decision 13), at /_patai/sign-in/ on the node's own
// address, the same for every app, as "Sign in with Google" is: an app sends a signed-out browser here with ?app= and
// ?next=, and it goes back there once the person has signed in. It says which app asked, by its manifest's title, and
// nothing else of the app's. It talks only to /_patai/api/, and the node says where it may go afterwards (continue).
// Its look is patai's, as Patrick approved it on Chat's page: the form over Breathe's rings.

type Step = "loading" | "sign-in" | "recover" | "choose" | "codes"

class Refused extends Error {
  constructor(
    readonly status: number,
    readonly code: string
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
  if (!response.ok) throw new Refused(response.status, typeof data.code === "string" ? data.code : "unknown")
  return data as T
}

function words(failure: unknown): string {
  if (!(failure instanceof Refused)) return "Not possible now."
  switch (failure.code) {
    case "bad-login":
      return "Wrong name or password."
    case "throttled":
      return "Too many tries. Wait, then try again."
    case "bad-code":
      return "Wrong name or code."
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
  const [then, setThen] = useState<"choose" | "leave">("leave")
  const [sent, setSent] = useState(0)

  useEffect(() => {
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
        window.location.replace(target.next)
      } catch {
        setStep(query.get("recover") === "1" ? "recover" : "sign-in")
      }
    }
    void start()
  }, [])

  const leave = () => window.location.replace(next)
  const go = (where: "choose" | "leave") => (where === "choose" ? setStep("choose") : leave())

  // An owner's codes come before choosing a password (lib/sign-in-steps.ts): the node gives them only now.
  const after = (result: SignedIn, password: string) => {
    setTyped(password)
    const where = afterSignIn(result)
    if (where === "codes") {
      setCodes(result.recovery_codes ?? [])
      setThen(afterCodes(result))
      setStep("codes")
      return
    }
    go(where)
  }

  const submit = (action: (form: FormData) => Promise<void>) => async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await action(new FormData(event.currentTarget))
    } catch (failure) {
      setError(words(failure))
    } finally {
      setBusy(false)
    }
  }

  const value = (form: FormData, name: string) => String(form.get(name) ?? "")

  const title =
    step === "choose" ? "Choose a password" : step === "codes" ? "Save your recovery codes" : step === "recover" ? "Use a recovery code" : `Sign in to ${node || "this node"}`
  const link = "text-center text-sm text-muted-foreground underline underline-offset-3"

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
                <p className="font-medium">{title}</p>
                {app && (step === "sign-in" || step === "loading") && (
                  <p className="text-sm text-muted-foreground">to continue to {app}</p>
                )}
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
                  const result = await call<SignedIn>("sign-in", "POST", { username: value(form, "username"), password })
                  after(result, password)
                })}
              >
                <Field label="Username" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required />
                <Field label="Password" name="password" type="password" autoComplete="current-password" required />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy} className="rounded-full">
                  {busy ? "Signing in…" : "Sign in"}
                </Button>
                <Muted>Forgot your password? Ask an owner.</Muted>
              </form>
            )}

            {step === "recover" && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
                  await call("recover", "POST", {
                    username: value(form, "username"),
                    code: value(form, "code"),
                    password: value(form, "password"),
                  })
                  const result = await call<SignedIn>("sign-in", "POST", {
                    username: value(form, "username"),
                    password: value(form, "password"),
                  })
                  after(result, value(form, "password"))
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

            {step === "choose" && (
              <form
                className="grid gap-5"
                onSubmit={submit(async (form) => {
                  if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
                  await call("password", "POST", { current: typed || value(form, "current"), password: value(form, "password") })
                  const me = await call<SignedIn>("me")
                  if (me.must_change_password) throw new Refused(400, "unknown")
                  leave()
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
                <Muted>Shown once. Each signs you in once if you forget your password.</Muted>
                <CodeList codes={codes} name={node || "node"} />
                <SavedThem onDone={() => go(then)} className="rounded-full" />
              </div>
            )}
          </div>

          {step === "sign-in" && (
            <button
              type="button"
              className={link}
              onClick={() => {
                setError(null)
                setStep("recover")
              }}
            >
              Use a recovery code
            </button>
          )}
          {step === "recover" && (
            <button
              type="button"
              className={link}
              onClick={() => {
                setError(null)
                setStep("sign-in")
              }}
            >
              Back
            </button>
          )}
        </div>
      </main>
    </Settled>
  )
}
