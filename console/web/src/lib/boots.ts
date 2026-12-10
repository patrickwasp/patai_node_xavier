// The node's starts, as the Logs page names them: this one, the one before, and so many ago, each with when it ran,
// as far as its journal says. A date the journal didn't give, or gave wrong, is left out, never a failure.
import type { LogBoot } from "./types.ts"

export const timeFormat = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" })
const dayFormat = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" })

/** A date, or null where there's none or it isn't one. */
function date(value: string | undefined): Date | null {
	if (!value) return null
	const at = new Date(value)
	return Number.isNaN(at.getTime()) ? null : at
}

export function bootLabel(boot: LogBoot): string {
	if (boot.index === 0) return "This start"
	const from = date(boot.first)
	const to = date(boot.last)
	let span = ""
	if (from && to) span = ` · ${dayFormat.format(from)} ${timeFormat.format(from)} to ${timeFormat.format(to)}`
	else if (from) span = ` · from ${dayFormat.format(from)} ${timeFormat.format(from)}`
	return `${boot.index === -1 ? "The start before" : `${-boot.index} starts ago`}${span}`
}
