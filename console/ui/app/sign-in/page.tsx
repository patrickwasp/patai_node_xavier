"use client"

import { type FormEvent, useEffect, useState } from "react"

import { CopyButton, ErrorNote, Field, Muted, Spinner } from "@/components/common"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"

// The node's one sign-in page (patai_docs notes/people.md, 3), at /_patai/sign-in/ on every origin it serves: each app's
// and the console's. It talks only to /_patai/api/, which is the node's everywhere, never to an app or the console's
// own API, and goes back to next on the same origin when it's done.

type Step = "loading" | "sign-in" | "recover" | "choose" | "codes"

type SignedIn = {
  person: { name: string; role: string }
  must_change_password: boolean
  recovery_codes?: string[]
}

class Refused extends Error {
  constructor(
    readonly status: number,
    readonly code: string
  ) {
    super(code)
  }
}

async function call<T>(path: string, method = "GET", body?: unknown): Promise<T> {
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

/** Only a path on this origin: never another site. */
function safeNext(raw: string | null): string {
  if (!raw || !raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\") || raw.startsWith("/_patai/")) {
    return "/"
  }
  return raw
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
  const [next, setNext] = useState("/")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [typed, setTyped] = useState("")
  const [codes, setCodes] = useState<string[]>([])

  useEffect(() => {
    const query = new URLSearchParams(window.location.search)
    const target = safeNext(query.get("next"))
    setNext(target)
    call<{ name: string }>("health")
      .then((health) => {
        setNode(health.name)
        document.title = `Sign in · ${health.name}`
      })
      .catch(() => {})
    const start = async () => {
      if (query.get("switch") === "1") await call("sign-out", "POST", {}).catch(() => {})
      try {
        const me = await call<SignedIn>("me")
        if (me.must_change_password) {
          setStep("choose")
          return
        }
        window.location.replace(target)
      } catch {
        setStep(query.get("recover") === "1" ? "recover" : "sign-in")
      }
    }
    void start()
  }, [])

  const leave = () => window.location.replace(next)

  const after = (result: SignedIn, password: string) => {
    setTyped(password)
    if (result.must_change_password) {
      setStep("choose")
      return
    }
    if (result.recovery_codes?.length) {
      setCodes(result.recovery_codes)
      setStep("codes")
      return
    }
    leave()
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

  return (
    <main className="mx-auto grid min-h-svh w-full max-w-sm content-center gap-4 px-4 py-8">
      <header className="grid gap-1 text-center">
        <p className="font-mono text-sm text-muted-foreground">{node || " "}</p>
        <h1 className="text-xl font-semibold">
          {step === "choose" ? "Choose a password" : step === "codes" ? "Recovery codes" : step === "recover" ? "Use a recovery code" : "Sign in"}
        </h1>
      </header>

      {step === "loading" && (
        <div role="status" className="flex justify-center py-8">
          <Spinner />
          <span className="sr-only">Loading</span>
        </div>
      )}

      {step === "sign-in" && (
        <>
          <Card>
            <CardContent>
              <form
                className="grid gap-4"
                onSubmit={submit(async (form) => {
                  const password = value(form, "password")
                  const result = await call<SignedIn>("sign-in", "POST", { username: value(form, "username"), password })
                  after(result, password)
                })}
              >
                <Field label="Username" name="username" autoComplete="username" autoCapitalize="none" spellCheck={false} required />
                <Field label="Password" name="password" type="password" autoComplete="current-password" required />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy}>
                  {busy ? "Signing in…" : "Sign in"}
                </Button>
              </form>
            </CardContent>
          </Card>
          <Muted>Forgot your password? Ask an owner.</Muted>
          <button
            type="button"
            className="text-center text-sm text-muted-foreground underline underline-offset-3"
            onClick={() => {
              setError(null)
              setStep("recover")
            }}
          >
            Use a recovery code
          </button>
        </>
      )}

      {step === "recover" && (
        <>
          <Card>
            <CardContent>
              <form
                className="grid gap-4"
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
                <Field label="New password" name="password" type="password" autoComplete="new-password" hint="At least 10 characters." required />
                <Field label="New password again" name="again" type="password" autoComplete="new-password" required />
                <ErrorNote>{error}</ErrorNote>
                <Button type="submit" size="lg" disabled={busy}>
                  {busy ? "Working…" : "Set password and sign in"}
                </Button>
              </form>
            </CardContent>
          </Card>
          <Muted>
            No codes left: <code className="font-mono">sudo patai-console reset-owner &lt;username&gt;</code> on the node.
          </Muted>
          <button
            type="button"
            className="text-center text-sm text-muted-foreground underline underline-offset-3"
            onClick={() => {
              setError(null)
              setStep("sign-in")
            }}
          >
            Back
          </button>
        </>
      )}

      {step === "choose" && (
        <Card>
          <CardContent>
            <form
              className="grid gap-4"
              onSubmit={submit(async (form) => {
                if (value(form, "password") !== value(form, "again")) throw new Refused(400, "mismatch")
                await call("password", "POST", { current: typed || value(form, "current"), password: value(form, "password") })
                const me = await call<SignedIn & { recovery_codes?: string[] }>("me")
                if (me.must_change_password) throw new Refused(400, "unknown")
                leave()
              })}
            >
              {!typed && (
                <Field label="Password you were given" name="current" type="password" autoComplete="current-password" required />
              )}
              <Field label="New password" name="password" type="password" autoComplete="new-password" hint="At least 10 characters." required />
              <Field label="New password again" name="again" type="password" autoComplete="new-password" required />
              <ErrorNote>{error}</ErrorNote>
              <Button type="submit" size="lg" disabled={busy}>
                {busy ? "Working…" : "Continue"}
              </Button>
            </form>
          </CardContent>
        </Card>
      )}

      {step === "codes" && (
        <Card>
          <CardContent className="grid gap-4">
            <Muted>Shown once. Each signs you in once if you forget your password.</Muted>
            <ul className="grid grid-cols-2 gap-2 font-mono text-sm">
              {codes.map((code) => (
                <li key={code}>{code}</li>
              ))}
            </ul>
            <CopyButton text={codes.join("\n")} label="Copy" />
            <Button size="lg" onClick={leave}>
              Continue
            </Button>
          </CardContent>
        </Card>
      )}
    </main>
  )
}
