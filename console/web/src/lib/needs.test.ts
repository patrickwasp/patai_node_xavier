import assert from "node:assert/strict"
import { test } from "node:test"

import { isLogSource } from "./labels.ts"
import { needsOf, reportedLine, type NeedsInput } from "./needs.ts"
import type { Report } from "./report.ts"

const NOW = Date.parse("2026-12-06T12:00:00Z")
const GB = 1e9
const report = (over: Partial<Report> = {}): Report => ({
  generated: "2026-12-06T11:59:30Z", clockSynced: true, clockSet: false, uptime: 3600, state: "running", failed: [],
  release: "2026.12.06-1", bootedSlot: "A", primarySlot: "A", slots: [], channel: "stable",
  lastCheck: { time: null, ok: true, detail: null }, lastSuccess: "2026-12-06T03:00:00Z", cpuC: null, gpuC: null,
  boardC: null, fanPwm: null, powerModeId: null, powerModeName: null,
  disks: [{ key: "data", label: "Models and data", disk: { size: 100 * GB, used: 10 * GB } }], nvmePresent: true,
  dataState: "ready", workload: { stack: "chat", apps: ["chat"], state: "running", healthy: true }, rollbacks: [],
  addresses: [], ...over,
})
const slots = [
  { name: "A", state: "normal", version: "2026.12.06-1", booted: true, primary: true },
  { name: "B", state: "normal", version: "", booted: false, primary: false },
]
const check = (offered: string) => ({ time: "", ok: true, detail: "", offered })
const updates = { channel: "stable", check: check("2026.12.06-1"), tried: "", installing: false, percent: 0, step: "", history: [], slots }
const well: NeedsInput = {
  report: report(), release: "2026.12.06-1", updates, backups: { last: { state: "succeeded", updated_at: "" } },
  domain: { warn: false }, now: NOW,
}
const lines = (over: Partial<NeedsInput>) => needsOf({ ...well, ...over }).map((n) => `${n.level} ${n.what}: ${n.line} ${n.href}`)
const reported = (over: Partial<Report>) => lines({ report: report(over) })

test("nothing while all is well, or while nothing has answered", () => {
  assert.deepEqual(lines({}), [])
  assert.deepEqual(lines({ report: null, updates: null, backups: null, domain: null }), [])
})

test("a passing state isn't a need: starting, shutting down, an app on its way up", () => {
  assert.deepEqual(reported({ state: "starting" }), [])
  assert.deepEqual(reported({ state: "stopping" }), [])
  assert.deepEqual(reported({ workload: { stack: "chat", apps: ["chat"], state: "starting", healthy: false } }), [])
  assert.deepEqual(reported({ clockSynced: false, uptime: 60 }), [])
})

test("a part that stopped, in the owner's words, once however many of its units did", () => {
  assert.deepEqual(reported({ failed: ["patai-workload.service", "docker.service"] }), ["bad Apps: Stopped working /logs/?source=workloads"])
  assert.deepEqual(reported({ failed: ["nvpmodel.service"] }), ["bad nvpmodel: Stopped working /logs/"])
  assert.deepEqual(reported({ state: "degraded" }), ["bad The node: A part stopped /logs/"])
})

test("a part's log is one there is", () => {
  const units = ["docker", "patai-data-disk", "patai-update", "patai-restore", "patai-network", "tailscaled", "patai-power-mode", "patai-screen"]
  for (const { href } of needsOf({ ...well, report: report({ failed: units.map((unit) => `${unit}.service`) }) })) {
    const source = new URLSearchParams(href.split("?")[1] ?? "").get("source")
    assert.ok(source === null || isLogSource(source), href)
  }
})

test("the data disk: waiting for an answer, missing, or nearly full", () => {
  assert.deepEqual(reported({ dataState: "foreign" }), ["warn Data disk: Isn't set up /system/disk/"])
  assert.deepEqual(reported({ nvmePresent: false }), ["warn Data disk: Not found: apps can't run /system/disk/"])
  const full = (key: string, label: string) => ({ disks: [{ key, label, disk: { size: 100 * GB, used: 96 * GB } }] })
  assert.deepEqual(reported(full("data", "Models and data")), ["warn Data disk: 96% full, 4.0 GB left /apps/"])
  assert.deepEqual(reported(full("root", "System")), ["warn Storage: System: 96% full, 4.0 GB left /status/machine/"])
})

test("an app that isn't answering is named when only it is on", () => {
  const silent = (apps: string[]) => reported({ workload: { stack: apps[0], apps, state: "running", healthy: false } })
  assert.deepEqual(silent(["chat"]), ["warn Chat: Isn't answering /apps/chat/"])
  assert.deepEqual(silent(["chat", "ai-api"]), ["warn An app: Isn't answering /apps/"])
  const partly = { stack: "chat", apps: ["chat"], state: "partly running", healthy: false }
  assert.deepEqual(reported({ workload: partly }), ["warn Chat: Partly running /apps/chat/"])
  assert.deepEqual(reported({ workload: partly, failed: ["patai-workload.service"] }), ["bad Apps: Stopped working /logs/?source=workloads"])
})

test("the clock, update checks, the domain and backups", () => {
  assert.deepEqual(reported({ clockSynced: false }), ["warn Clock: The node doesn't know the date /system/clock/"])
  assert.deepEqual(reported({ clockSynced: false, clockSet: true }), [])
  const failing = { lastCheck: { time: null, ok: false, detail: "no route" } }
  assert.deepEqual(reported(failing), [])
  assert.deepEqual(reported({ ...failing, lastSuccess: "2026-11-27T12:00:00Z" }), ["warn Updates: Not checked for 9 days /updates/"])
  const never = { ...failing, lastSuccess: null }
  assert.deepEqual(reported({ ...never, uptime: 2 * 86_400 }), ["warn Updates: The update channel has never worked /updates/"])
  assert.deepEqual(reported(never), [])
  assert.deepEqual(reported({ ...failing, channel: null, lastSuccess: "2026-11-27T12:00:00Z" }), [])
  const domain = (not_after: string) => lines({ domain: { warn: true, name: "node.example.com", not_after } })
  assert.deepEqual(domain("2026-12-12T12:00:00Z"), ["warn node.example.com: Its certificate isn't renewing /system/domain/"])
  assert.equal(domain("2026-12-07T01:00:00Z")[0].split(" ")[0], "bad")
  assert.match(lines({ backups: { last: { state: "failed", updated_at: "2026-12-06T03:00:00Z" } } })[0], /^warn Backups: The last one failed, .* \/backups\/$/)
})

test("an update is one need, ready or waiting for a restart, and none on its way in", () => {
  const offered = { ...updates, check: check("2026.12.08-1") }
  assert.deepEqual(lines({ updates: offered }), ["unknown Update: 2026.12.08-1 is ready /updates/"])
  assert.deepEqual(lines({ updates: { ...offered, installing: true } }), [])
  const waiting = [{ ...slots[0], primary: false }, { ...slots[1], version: "2026.12.08-1", primary: true }]
  assert.deepEqual(lines({ updates: { ...offered, slots: waiting } }), ["unknown Update: Restart to finish 2026.12.08-1 /updates/"])
})

test("worst first", () => {
  const all = needsOf({
    ...well, updates: { ...updates, check: check("2026.12.08-1") }, report: report({ nvmePresent: false, failed: ["x.service"] }),
  })
  assert.deepEqual(all.map((need) => need.id), ["part", "disk", "update"])
})

test("the line under the figures says when they're from, or what's passing", () => {
  const at = () => "12:59"
  assert.equal(reportedLine(report(), 30, at), "Reported at 12:59.")
  assert.equal(reportedLine(report(), 1260, at), "Last reported 21 minutes ago.")
  assert.equal(reportedLine(report({ state: "starting" }), 30, at), "Starting.")
  assert.match(reportedLine(null, null, at), /first report/)
})
