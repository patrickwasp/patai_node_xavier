// Passkeys in the browser (patai_docs notes/two-step.md): WebAuthn's JSON forms, which the node's go-webauthn speaks.

/** Whether passkeys can work at this page's name: one with a certificate browsers trust, the tailnet's or an owner's
 * domain, never .local, an address or a bare name. The node says the same (twostep.go, passkeyName). */
export function passkeysHere(): boolean {
  if (typeof window === "undefined" || !window.PublicKeyCredential || !window.isSecureContext) return false
  const host = window.location.hostname.toLowerCase().replace(/\.$/, "")
  if (!host.includes(".") || host.endsWith(".local") || host === "localhost") return false
  if (/^[\d.]+$/.test(host) || host.includes(":") || host.startsWith("[")) return false
  return true
}

type Options = { publicKey: unknown }

/** Makes a passkey with the node's options: the browser asks for Face ID, a fingerprint or a PIN. */
export async function makePasskey(options: Options): Promise<unknown> {
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey as PublicKeyCredentialCreationOptionsJSON)
  const made = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null
  if (!made) throw new Error("no passkey")
  return made.toJSON()
}

/** Signs the node's challenge with a passkey the person picks. */
export async function signWithPasskey(options: Options): Promise<unknown> {
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey as PublicKeyCredentialRequestOptionsJSON)
  const got = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null
  if (!got) throw new Error("no passkey")
  return got.toJSON()
}

/** The browser's answer when the person closed its prompt, or it had no passkey for this name. */
export const cancelled = (failure: unknown) =>
  failure instanceof DOMException && (failure.name === "NotAllowedError" || failure.name === "AbortError")
