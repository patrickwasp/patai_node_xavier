import assert from "node:assert/strict"
import { test } from "node:test"

import { byPower, clockLine, difference, diskLine, domainLine, networkLine, powerLine, tailscaleLine } from "./system.ts"
import type { CertificateStatus, ClockStatus, DiskStatus, DomainStatus, NetworkStatus, PowerModeInfo, PowerStatus, TailscaleStatus } from "./types.ts"

const network = (ports: object[]) => ({ ports }) as NetworkStatus
const port = (label: string, over: object = {}) => ({ label, interface: "eth0", carrier: true, addresses: ["192.168.1.40/24"], ...over })

test("nothing is said of what hasn't answered yet", () => {
	for (const line of [networkLine, tailscaleLine, powerLine]) assert.equal(line(undefined), null)
	assert.equal(diskLine(undefined, null), null)
	assert.equal(clockLine(undefined, "America/New_York"), null)
	assert.equal(domainLine(undefined, undefined), null)
})

test("the network: the ports with a cable and their addresses", () => {
	assert.equal(networkLine(network([port("Port 1"), port("Port 2", { carrier: false })])), "Port 1 · 192.168.1.40")
	assert.equal(networkLine(network([port("Port 1", { addresses: [] })])), "Port 1 · No address")
	assert.equal(networkLine(network([port("Port 1", { carrier: false })])), "No cable")
})

test("Tailscale, in the owner's words", () => {
	const at = (over: object) => tailscaleLine({ available: true, on: true, state: "Running", ...over } as TailscaleStatus)
	assert.equal(at({ name: "node.tail1.ts.net" }), "Tailscale · node.tail1.ts.net")
	assert.equal(at({ on: false }), "Off")
	assert.equal(at({ expired: true }), "Signed out: its key ran out")
	assert.equal(at({ state: "NeedsLogin" }), "Waiting for you to sign in")
	assert.equal(at({ available: false }), "Not in this release")
})

test("the node's own names, each once, and one still on its way", () => {
	const domain = (state: string, name?: string) => ({ state, name }) as DomainStatus
	const own = { owner: { names: ["node.example.ca", "home.example.ca"] } } as CertificateStatus
	assert.equal(domainLine(domain("off"), { owner: null } as unknown as CertificateStatus), "Off")
	const broken = { owner: null, problem: "the key doesn't match" } as CertificateStatus
	assert.equal(domainLine(domain("off"), broken), "Your certificate isn't in use")
	assert.equal(domainLine(domain("on", "node.example.ca"), own), "node.example.ca, home.example.ca")
	assert.equal(domainLine(domain("getting", "node.example.ca"), undefined), "node.example.ca · Getting its certificate")
})

test("the clock, the disk and the power mode", () => {
	const clock = (over: object) => clockLine({ synced: false, set: null, ...over } as ClockStatus, "America/New_York")
	assert.equal(clock({ synced: true }), "Automatic · America/New York")
	assert.equal(clock({ set: { ago_s: 60 } }), "Set by hand · America/New York")
	assert.equal(clock({}), "Not set · America/New York")
	assert.equal(diskLine({ state: "absent", size: 0, used: 0 }, null), "Not found")
	// The node answers 0 for a disk in use: its figures are the report's.
	const ready: DiskStatus = { state: "ready", size: 256e9, used: 0 }
	assert.equal(diskLine(ready, { size: 251e9, used: 179e9 }), "179 GB of 251 GB")
	assert.equal(diskLine(ready, null), "256 GB")
	assert.equal(powerLine({ current: 0, modes: [{ id: 0, name: "MAXN" }] } as PowerStatus), "Maximum")
	const modes = ["MAXN", "MODE_30W_ALL", "MODE_10W"].map((name, id) => ({ id, name, cores: 8 }) as PowerModeInfo)
	assert.deepEqual(modes.sort(byPower).map((mode) => mode.name), ["MODE_10W", "MODE_30W_ALL", "MAXN"])
})

test("two clocks within a minute agree", () => {
	assert.equal(difference(30_000), null)
	assert.equal(difference(-3 * 3_600_000), "3 hours behind it")
})
