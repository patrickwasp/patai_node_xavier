// The node's API: one thin wrapper around fetch, the same-origin cookie, and failures in a person's words.
import { sentence } from "../format.ts"
import type { Job } from "../types.ts"
import { bootstrap } from "./bootstrap.ts"

/** The node's sign-in page, at its own address, which comes back to where it was sent from. */
export function signInPage(next = window.location.pathname + window.location.search): string {
	return `/_patai/sign-in/?next=${encodeURIComponent(next)}`
}

export class ApiError extends Error {
	readonly status: number
	readonly code: string
	/** Seconds the node said to wait, from Retry-After. */
	readonly retryAfter: number

	constructor(status: number, code: string, message: string, retryAfter = 0) {
		super(message)
		this.status = status
		this.code = code
		this.retryAfter = retryAfter
	}
}

/** A problem with what someone typed, found before asking the node. */
export class FormError extends Error {}

/** Something that may lose the node for a while on purpose (a network change, a restart): while it holds, a failure
 * isn't a reason to leave for the sign-in page. */
let holding = 0
export function holdSignIn(): () => void {
	holding++
	let done = false
	return () => {
		if (!done) holding--
		done = true
	}
}

type Options = {
	method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"
	body?: unknown
	headers?: Record<string, string>
	timeoutMs?: number
	/** Hand a 401 back to the caller instead of going to the sign-in page. */
	anonymous?: boolean
	signal?: AbortSignal
}

/** A request to the node's API. */
export async function api<T = void>(path: string, options: Options = {}): Promise<T> {
	const { method = "GET", body, headers = {}, timeoutMs = 30_000, anonymous = false, signal } = options
	if (body !== undefined) headers["Content-Type"] = "application/json"

	// A node that has gone away doesn't always refuse the connection: a phone can wait a long time.
	const controller = new AbortController()
	const timer = setTimeout(() => controller.abort(), timeoutMs)
	signal?.addEventListener("abort", () => controller.abort(), { once: true })
	let response: Response
	try {
		response = await fetch(path, {
			method,
			headers,
			body: body === undefined ? undefined : JSON.stringify(body),
			credentials: "same-origin",
			cache: "no-store",
			signal: controller.signal,
		})
	} catch {
		throw new ApiError(0, "unreachable", "the node didn't answer")
	} finally {
		clearTimeout(timer)
	}

	if (response.ok) {
		if (response.status === 204) return undefined as T
		return (await response.json()) as T
	}
	const failure = await response.json().catch(() => null)
	const error = refusal(response.status, failure, Number(response.headers.get("Retry-After")) || 0)
	// While something holds the sign-in page off (a restart, a network change), the caller hears of it.
	if (error.code === "login" && !anonymous) {
		if (holding > 0) throw error
		return leaveForSignIn()
	}
	// The node has gone into recovery since this page came: its page says so. A page that came in recovery already
	// says so, and doesn't ask again.
	if (error.code === "recovery" && bootstrap()?.identity.state !== "recovery") window.location.reload()
	throw error
}

export function refusal(status: number, failure: { code?: unknown; error?: unknown } | null, retryAfter = 0): ApiError {
	const code = typeof failure?.code === "string" ? failure.code : "unknown"
	const message = typeof failure?.error === "string" ? failure.error : "something went wrong"
	return new ApiError(status, code, message, retryAfter)
}

/** Off to the sign-in page, unless something holds it (holdSignIn), when it stays. The returned promise never settles:
 * the page is leaving, or waiting for what held it, and nothing should show this as an error meanwhile. */
export function leaveForSignIn<T>(): Promise<T> {
	if (holding === 0) window.location.assign(signInPage())
	return new Promise<T>(() => {})
}

/** An upload under way: how far it is, and a way to stop it. */
export type Upload<T> = { done: Promise<T>; cancel: () => void }

/** Sends a file as the body of a POST or PUT. fetch can't say how far an upload has got, so this is XHR. */
export function sendFile<T>(
	path: string,
	file: Blob,
	onProgress: (sent: number, total: number) => void,
	method: "POST" | "PUT" = "POST",
): Upload<T> {
	const request = new XMLHttpRequest()
	const done = new Promise<T>((resolve, reject) => {
		request.open(method, path)
		request.setRequestHeader("Content-Type", "application/octet-stream")
		request.upload.onprogress = (event) => {
			if (event.lengthComputable) onProgress(event.loaded, event.total)
		}
		request.onerror = () => reject(new ApiError(0, "unreachable", "the node didn't answer"))
		request.onabort = () => reject(new ApiError(0, "cancelled", "cancelled"))
		request.onload = () => {
			let body = null
			try {
				body = JSON.parse(request.responseText)
			} catch {
				// A proxy's error page, or nothing. The status says enough.
			}
			if (request.status >= 200 && request.status < 300) {
				resolve(body as T)
				return
			}
			const error = refusal(request.status, body)
			if (error.code === "login") void leaveForSignIn()
			else reject(error)
		}
		request.send(file)
	})
	return { done, cancel: () => request.abort() }
}

/** Asks for a file and saves it as name. It's held in memory on the way, so it's for small files. */
export async function download(path: string, name: string, body?: unknown, timeoutMs = 120_000): Promise<void> {
	const controller = new AbortController()
	const timer = setTimeout(() => controller.abort(), timeoutMs)
	let blob: Blob
	try {
		const response = await fetch(path, {
			method: "POST",
			headers: body === undefined ? {} : { "Content-Type": "application/json" },
			body: body === undefined ? undefined : JSON.stringify(body),
			credentials: "same-origin",
			cache: "no-store",
			signal: controller.signal,
		})
		if (!response.ok) {
			const error = refusal(response.status, await response.json().catch(() => null))
			if (error.code === "login") return leaveForSignIn()
			throw error
		}
		blob = await response.blob()
	} catch (error) {
		if (error instanceof ApiError) throw error
		throw new ApiError(0, "unreachable", "the node didn't answer")
	} finally {
		clearTimeout(timer)
	}
	saveBlob(blob, name)
}

/** Saves what's in memory as a file. */
export function saveBlob(blob: Blob, name: string) {
	const url = URL.createObjectURL(blob)
	const link = document.createElement("a")
	link.href = url
	link.download = name
	document.body.append(link)
	link.click()
	link.remove()
	setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

/** What to tell a person about any failure. */
export function plainError(error: unknown): string {
	if (error instanceof FormError) return error.message
	if (error instanceof ApiError) {
		switch (error.code) {
			case "unreachable":
				return "The node didn't answer. Check that you're still on its network, then try again."
			case "starting":
				return "The node is still starting. Try again in a minute."
			case "throttled":
				return "Too many attempts. Wait a while, then try again."
			case "storage":
				return "The node can't record this change, so it wasn't made. Its storage may be full."
			case "recovery":
				return "This node needs service."
		}
		return sentence(error.message)
	}
	return "Something went wrong. Try again."
}

/** A random string. crypto.randomUUID needs a secure context, which a self-signed certificate may not get. */
function randomKey(): string {
	const bytes = crypto.getRandomValues(new Uint8Array(16))
	return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("")
}

/** Asks the node to do something slow. Call once per click, so a retry of the same click can't do it twice. */
export function startJob(path: string, body?: unknown): Promise<Job> {
	return api<Job>(path, { method: "POST", body, headers: { "Idempotency-Key": randomKey() } })
}

export function jobFinished(job: Job): boolean {
	return job.state === "succeeded" || job.state === "failed"
}

export const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))
