// The sign-in page's own requests to /_patai/api/. A refusal is the node's code, which the page puts in its own words
// (words), and a 401 is an answer here, never a reason to leave for the sign-in page, as api() would.
import { resource } from "#lib/state/cache.svelte.ts"
import { loadQr, type Started } from "#lib/twostep.ts"
import { cancelled } from "#lib/webauthn.ts"

export type Step =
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

export class Refused extends Error {
	constructor(
		readonly status: number,
		readonly code: string,
		readonly retryAfter = 0,
	) {
		super(code)
	}
}

/** A request to the node's sign-in API, by its path under /_patai/api/. */
export function call<T>(path: string, method = "GET", body?: unknown): Promise<T> {
	return send<T>(`/_patai/api/${path}`, method, body)
}

async function send<T>(path: string, method = "GET", body?: unknown): Promise<T> {
	let response: Response
	try {
		response = await fetch(path, {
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
			Number(response.headers.get("Retry-After")) || 0,
		)
	}
	return data as T
}

/** One of the page's first GETs: its answer as it came with the page, or, where it didn't (pnpm dev), asked here. */
export async function first<T>(path: string): Promise<T> {
	const kept = resource<T>(path)
	if (kept.data !== undefined) return kept.data
	if (kept.failure) throw new Refused(kept.failure.status, kept.failure.code)
	const data = await send<T>(path)
	kept.set(data)
	return data
}

/**
 * Setting up an authenticator, as owners require: a new key, shown with the page, its QR drawn with it. Right after the
 * sign-in that asked for it the node needs nothing more; later it takes the password, and without one the person signs
 * in again: null, signed out.
 */
export async function startSetup(password: string): Promise<Started | null> {
	try {
		const started = await call<Started>("two-step/authenticator", "POST", password ? { current_password: password } : {})
		await loadQr().catch(() => {})
		return started
	} catch (failure) {
		if (!(failure instanceof Refused && failure.code === "password-needed")) throw failure
		await call("sign-out", "POST", {}).catch(() => {})
		return null
	}
}

/** A wait in words: seconds under a minute, then minutes. */
const minutes = (seconds: number) => (seconds < 60 ? `${Math.max(1, seconds)} s` : `${Math.ceil(seconds / 60)} min`)

export function words(failure: unknown, step: Step): string {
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
