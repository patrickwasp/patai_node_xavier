"use client"

import { type FormEvent, useEffect, useState } from "react"

import { CopyButton, ErrorNote, Field, Muted, Spinner } from "@/components/common"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"

// The node's one sign-in page (patai_docs notes/people.md, 3), at /_patai/sign-in/ on every origin it serves: each app's
// and the console's. It talks only to /_patai/api/, which is the node's everywhere, never to an app or the console's
// own API, and goes back to next on the same origin when it's done.

type Step = "loading" | "sign-in" | "recover" | "choose" | "codes"

// The app's look on its own origin (patai_docs notes/app-sign-in.md, 1): its title, a line, its mark as an image and two
// colours for light and dark, from its manifest in the signed release. Only data: nothing of the app's runs here.
type Shades = { light: string; dark: string }
type Look = { title: string; line?: string; mark?: string; accent: Shades; background: Shades }

const HEX = /^#[0-9a-f]{6}$/

/** Black or white, whichever reads on the colour. */
function onColour(hex: string): string {
  const [r, g, b] = [1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16) / 255)
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.5 ? "#000000" : "#ffffff"
}

/** The look's colours as the page's variables, light and dark, or nothing if any isn't a plain colour. */
function lookStyle(look: Look): string {
  const colours = [look.accent.light, look.accent.dark, look.background.light, look.background.dark]
  if (!colours.every((colour) => HEX.test(colour))) return ""
  const vars = (accent: string, background: string) =>
    `--look-accent:${accent};--look-on-accent:${onColour(accent)};--look-bg:${background};--look-fg:${onColour(background)};`
  return `.look{${vars(look.accent.light, look.background.light)}}@media (prefers-color-scheme: dark){.look{${vars(look.accent.dark, look.background.dark)}}}`
}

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
  if (!raw || !raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\")) return "/"
  // An upstream app's sign-in comes back to the node's hand-off (patai_docs notes/app-sign-in.md, 2); nothing else of
  // the node's.
  if (raw.startsWith("/_patai/") && !raw.startsWith("/_patai/oidc/login?")) return "/"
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
  const [look, setLook] = useState<Look | null>(null)

  useEffect(() => {
    const query = new URLSearchParams(window.location.search)
    const target = safeNext(query.get("next"))
    setNext(target)
    const app = query.get("app")
    const lookPath = app ? `look?app=${encodeURIComponent(app)}` : "look"
    Promise.all([call<{ name: string }>("health"), call<{ look: Look | null }>(lookPath).catch(() => ({ look: null }))])
      .then(([health, dressed]) => {
        setNode(health.name)
        setLook(dressed.look)
        document.title = `Sign in · ${dressed.look?.title ?? health.name}`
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
        // An app asked for the password again (prompt=login): the form, even signed in.
        if (query.get("again") !== "1") {
          window.location.replace(target)
          return
        }
        setStep("sign-in")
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

  const style = look ? lookStyle(look) : ""
  const accent = style ? { background: "var(--look-accent)", color: "var(--look-on-accent)" } : undefined
  const title =
    step === "choose" ? "Choose a password" : step === "codes" ? "Recovery codes" : step === "recover" ? "Use a recovery code" : "Sign in"

  return (
    <div className={style ? "look min-h-svh" : "min-h-svh"} style={style ? { background: "var(--look-bg)", color: "var(--look-fg)" } : undefined}>
      {style && <style>{style}</style>}
      <main className="mx-auto grid min-h-svh w-full max-w-sm content-center gap-4 px-4 py-8">
        {look ? (
          <header className="grid justify-items-center gap-2 text-center">
            {look.mark && <img src={look.mark} alt="" className="size-12 rounded-[11px]" />}
            <h1 className="text-xl font-semibold">{step === "sign-in" || step === "loading" ? `Sign in to ${look.title}` : title}</h1>
            {look.line && <p className="text-sm opacity-70">{look.line}</p>}
          </header>
        ) : (
          <header className="grid gap-1 text-center">
            <p className="font-mono text-sm text-muted-foreground">{node || " "}</p>
            <h1 className="text-xl font-semibold">{title}</h1>
          </header>
        )}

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
                  <Button type="submit" size="lg" disabled={busy} style={accent}>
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
            {look && <p className="text-center text-xs opacity-60">Your patai account on {node || "this node"}.</p>}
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
                  <Button type="submit" size="lg" disabled={busy} style={accent}>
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
                <Button type="submit" size="lg" disabled={busy} style={accent}>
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
              <Button size="lg" onClick={leave} style={accent}>
                Continue
              </Button>
            </CardContent>
          </Card>
        )}
      </main>
    </div>
  )
}
