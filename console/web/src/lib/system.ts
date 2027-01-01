// System's words and sums: the clock, power modes, ports and certificates, framework-free.
import { bytes, duration, zoneLabel } from "./format.ts"
import { powerLabel } from "./labels.ts"
import type { Disk } from "./report.ts"
import type {
	CertificateStatus,
	ClockStatus,
	DiskStatus,
	DomainStatus,
	Identity,
	NetworkPort,
	NetworkStatus,
	OwnerCertificate,
	PowerModeInfo,
	PowerStatus,
	TailscaleStatus,
} from "./types.ts"

/** Closer than this, the two clocks agree as far as a page can tell. */
const SAME_CLOCK_MS = 60_000
/** How long before an owner's certificate runs out the page starts saying so. */
const RENEW_DAYS = 30

export function fullTime(ms: number): string {
	return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(new Date(ms))
}

/** A time to the minute, from an ISO time or ms. */
export function shortTime(at: string | number): string {
	return new Intl.DateTimeFormat(undefined, { timeStyle: "short" }).format(new Date(at))
}

export function clockTime(ms: number): string {
	return new Intl.DateTimeFormat(undefined, { timeStyle: "medium" }).format(new Date(ms))
}

/** How far the node's clock is from this browser's, when that's worth saying. */
export function difference(ms: number): string | null {
	if (Math.abs(ms) < SAME_CLOCK_MS) return null
	return `${duration(Math.abs(ms) / 1000)} ${ms > 0 ? "ahead of" : "behind"} it`
}

/** What last set the node's clock. */
export function clockSource(clock: ClockStatus): string {
	if (clock.synced) return clock.server ?? "A time server"
	if (clock.set) return `By hand, ${duration(clock.set.ago_s)} ago`
	return "Nothing yet"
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
	return mode.id === defaultId ? `${powerLabel(mode.name)} (default)` : powerLabel(mode.name)
}

/** Whether a page at hostname reached the node by its name, which stops working when the name changes. */
export function byName(identity: Identity, hostname: string): boolean {
	const host = hostname.toLowerCase()
	return host === identity.name.toLowerCase() || host === `${identity.name.toLowerCase()}.local`
}

export function cable(port: NetworkPort): string {
	if (!port.carrier) return "No cable"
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

// What each of System's rows says under its name: the thing's value now. null while it isn't known.

/** "Port 1 · 192.168.1.40", the ports with a cable. */
export function networkLine(status: NetworkStatus | undefined): string | null {
	if (!status) return null
	const on = status.ports.filter((port) => port.interface && port.carrier)
	if (on.length === 0) return "No cable"
	return on.map((port) => `${port.label} · ${port.addresses[0]?.split("/")[0] ?? "No address"}`).join(", ")
}

/** Tailscale in the owner's words. */
export function tailscaleState(status: TailscaleStatus): string {
	if (!status.available) return "Not in this release"
	if (!status.on) return "Off"
	if (status.expired) return "Signed out: its key ran out"
	switch (status.state) {
		case "Running":
			return "On"
		case "NeedsLogin":
			return "Waiting for you to sign in"
		case "NeedsMachineAuth":
			return "Waiting for you to approve the node"
		case "starting":
		case "Starting":
		case "NoState":
			return "Starting"
		default:
			return "Not connected"
	}
}

export function tailscaleLine(status: TailscaleStatus | undefined): string | null {
	if (!status) return null
	const state = tailscaleState(status)
	return state === "On" ? ["Tailscale", status.name].filter(Boolean).join(" · ") : state
}

/** The owner's own name for the node, from Let's Encrypt or their own certificate. */
export function domainLine(domain: DomainStatus | undefined, certificate: CertificateStatus | undefined): string | null {
	if (!domain && !certificate) return null
	const names = [domain?.state !== "off" ? domain?.name : undefined, ...(certificate?.owner?.names ?? [])]
	const own = [...new Set(names.filter((name) => name !== undefined))]
	if (own.length === 0) return certificate?.problem ? "Your certificate isn't in use" : "Off"
	return domain?.state === "getting" ? `${own.join(", ")} · Getting its certificate` : own.join(", ")
}

export function clockLine(clock: ClockStatus | undefined, zone: string | undefined): string | null {
	if (!clock) return null
	return [clock.synced ? "Automatic" : clock.set ? "Set by hand" : "Not set", zone && zoneLabel(zone)].filter(Boolean).join(" · ")
}

export function powerLine(status: PowerStatus | undefined): string | null {
	const mode = status?.modes.find((each) => each.id === status.current)
	return mode ? powerLabel(mode.name) : null
}

const DISK_STATES: Record<Exclude<DiskStatus["state"], "ready">, string> = {
	undecided: "Has data from before",
	foreign: "Not set up",
	absent: "Not found",
	unmounted: "Didn't start",
}

export function diskLine(disk: DiskStatus | undefined, filled: Disk | null): string | null {
	if (!disk) return null
	if (disk.state !== "ready") return DISK_STATES[disk.state]
	return filled ? `${bytes(filled.used)} of ${bytes(filled.size)}` : bytes(disk.size)
}
