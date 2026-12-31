// What needs an owner now (lib/needs.ts), from the answers an owner's pages already have: the bar's first data brings
// Status, Updates and Backups. The domain's and the memory's are taken in once a page has asked for them; the bar asks
// for the domain itself, after it shows (watchDomain), as its answer waits on DNS.
import { needsOf, type Need, type NeedsInput } from "../needs.ts"
import { readStatus } from "../report.ts"
import { resource } from "./cache.svelte.ts"
import { identity } from "./node.svelte.ts"
import { every } from "./work.svelte.ts"

const DOMAIN = "/api/v1/domain"
const DOMAIN_EVERY_MS = 10 * 60_000

export function needs(): Need[] {
	const status = resource<unknown>("/api/v1/status").data
	return needsOf({
		report: status === undefined ? null : readStatus(status).report,
		release: identity().data?.release ?? "",
		updates: resource<NeedsInput["updates"]>("/api/v1/updates").data ?? null,
		backups: resource<NeedsInput["backups"]>("/api/v1/backups").data ?? null,
		domain: resource<NeedsInput["domain"]>(DOMAIN).data ?? null,
		memory: resource<NeedsInput["memory"]>("/api/v1/resources").data ?? null,
		now: Date.now(),
	})
}

export const needsCount = () => needs().length

/** What needs the owner on this page, in Status's words: the page says so too. */
export const needAt = (href: string) => needs().find((need) => need.href === href) ?? null

/** Keeps the domain's answer: it has no event of its own. For an $effect. */
export function watchDomain(): () => void {
	const domain = resource<unknown>(DOMAIN)
	if (!domain.loaded) void domain.refresh()
	return every(() => domain.refresh(), DOMAIN_EVERY_MS)
}
