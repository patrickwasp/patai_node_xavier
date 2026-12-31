// System's words and sums: the clock, power modes, ports and certificates, framework-free.
import { duration } from "./format.ts"
import { powerLabel } from "./labels.ts"
import type { ClockStatus, Identity, NetworkPort, OwnerCertificate, PowerModeInfo } from "./types.ts"

/** Closer than this, the two clocks agree as far as a page can tell. */
const SAME_CLOCK_MS = 2_000
/** How long before an owner's certificate runs out the page starts saying so. */
const RENEW_DAYS = 30

export function fullTime(ms: number): string {
	return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "medium" }).format(new Date(ms))
}

/** A time to the minute, from an ISO time or ms. */
export function shortTime(at: string | number): string {
	return new Intl.DateTimeFormat(undefined, { timeStyle: "short" }).format(new Date(at))
}

export function clockTime(ms: number): string {
	return new Intl.DateTimeFormat(undefined, { timeStyle: "medium" }).format(new Date(ms))
}

/** How far the node's clock is from this browser's. */
export function difference(ms: number): string {
	if (Math.abs(ms) < SAME_CLOCK_MS) return "Matches your browser."
	return `${duration(Math.abs(ms) / 1000)} ${ms > 0 ? "ahead of" : "behind"} your browser.`
}

/** What last set the node's clock. */
export function clockSource(clock: ClockStatus): string {
	if (clock.synced) return `A time server${clock.server ? `, ${clock.server}` : ""}`
	if (clock.set) return `An owner, ${duration(clock.set.ago_s)} ago`
	return "Nothing since the node started"
}

export function modeHint(mode: PowerModeInfo): string {
	if (!mode.cpu_mhz && !mode.gpu_mhz) return `${mode.cores} cores and graphics, with no limits`
	const cpu = mode.cpu_mhz ? ` up to ${(mode.cpu_mhz / 1000).toFixed(1)} GHz` : ""
	const gpu = mode.gpu_mhz ? `${mode.gpu_mhz} MHz` : "no limit"
	return `${mode.cores} cores${cpu}, graphics ${gpu}`
}

/** Lowest power first: by the watts in its name, with Maximum last, then by cores and clock. */
export function byPower(a: PowerModeInfo, b: PowerModeInfo): number {
	const watts = (mode: PowerModeInfo) => (mode.name === "MAXN" ? Infinity : Number(/(\d+)W/.exec(mode.name)?.[1] ?? Infinity))
	return watts(a) - watts(b) || a.cores - b.cores || (a.cpu_mhz ?? Infinity) - (b.cpu_mhz ?? Infinity)
}

export function modeName(mode: PowerModeInfo, defaultId: number | null): string {
	return mode.id === defaultId ? `${powerLabel(mode.name)} (the default)` : powerLabel(mode.name)
}

/** Whether a page at hostname reached the node by its name, which stops working when the name changes. */
export function byName(identity: Identity, hostname: string): boolean {
	const host = hostname.toLowerCase()
	return host === identity.name.toLowerCase() || host === `${identity.name.toLowerCase()}.local`
}

export function cable(port: NetworkPort): string {
	if (!port.carrier) return "Not connected"
	const speed = port.speed_mbps
	if (!speed) return "Connected"
	return `Connected, ${speed >= 1000 ? `${speed / 1000} Gb/s` : `${speed} Mb/s`}`
}

/** What's left of an owner's certificate by this browser's clock, which is the one a browser checks it with. */
export function lifeLeft(owner: OwnerCertificate, now = Date.now()): { level: "bad" | "warn" | null; text: string } {
	const left = (Date.parse(owner.not_after) - now) / 1000
	if (left <= 0) return { level: "bad", text: `It ran out ${duration(-left)} ago, so browsers refuse it at its names.` }
	if (left < RENEW_DAYS * 86_400) return { level: "warn", text: `It runs out in ${duration(left)}. The node doesn't renew it.` }
	return { level: null, text: "" }
}
