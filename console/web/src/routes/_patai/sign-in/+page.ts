// The sign-in page's start: who the node is, where to go afterwards, and who's signed in, as they came with the page,
// decide its first step before it shows, so the first paint is the form, whole (one paint). It's public and outside the
// session's layout, and /_patai/api/me answers 401 to someone signed out, so these are read here with the page's own
// calls (call.ts), never loadGets, whose api() would send a 401 back to this page.
import { fillAll } from "#lib/routes.ts"
import type { SignedIn } from "#lib/sign-in-steps.ts"
import { forget } from "#lib/state/cache.svelte.ts"
import type { Started } from "#lib/twostep.ts"
import { call, first, startSetup, type Step } from "./call.ts"

export const _gets = ["/_patai/api/health", "/_patai/api/me", "/_patai/api/continue?app={app?}&next={next?}"]

export type Start = {
	node: string
	app: string | null
	next: string
	step: Step
	started: Started | null
	/** Come to by a page change in the app: the page loads again by itself, with its first data. */
	reload?: boolean
}

/** Whether this is the page the document came as. A link's preload, or a page change in the app, runs this load while
 * the address is still the page before. */
const thisPage = (url: URL) => window.location.pathname.replace(/\/$/, "") === url.pathname.replace(/\/$/, "")

export async function load({ url }: { url: URL }): Promise<Start> {
	// Signing out (?switch=1), starting a key and leaving happen only on a page load of its own, never on a link's preload.
	if (!thisPage(url)) return { node: "", app: null, next: "/", step: "loading", started: null, reload: true }

	const query = url.searchParams
	const [health, mePath, asked] = fillAll(_gets, query)
	const node = first<{ name: string }>(health)
		.then((answer) => answer.name)
		.catch(() => "")
	// Where to go afterwards is the node's to say: an app's pages at this name, or a page here.
	const target = await first<{ app: string | null; next: string }>(asked).catch(() => ({ app: null, next: "/" }))
	const start = { node: await node, app: target.app, next: target.next, started: null }

	if (query.get("switch") === "1") {
		await call("sign-out", "POST", {}).catch(() => {})
		forget(mePath)
	}
	try {
		const me = await first<SignedIn>(mePath)
		if (me.must_change_password) return { ...start, step: "choose" }
		// An upstream app asked for the password again (prompt=login, oidc.go): the form, even signed in.
		if (query.get("again") === "1") return { ...start, step: "sign-in" }
		if (me.two_step_setup) {
			const started = await startSetup("")
			return started ? { ...start, step: "setup", started } : { ...start, step: "sign-in" }
		}
		window.location.replace(target.next)
		return { ...start, step: "loading" }
	} catch {
		return { ...start, step: query.get("recover") === "1" ? "recover" : "sign-in" }
	}
}
