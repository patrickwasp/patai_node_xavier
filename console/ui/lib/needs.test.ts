import assert from "node:assert/strict"
import { test } from "node:test"

import { needsOf, type NeedsInput } from "./needs.ts"
import type { Report } from "./report.ts"

const report = (over: Partial<Report> = {}): Report => ({
  generated: null, clockSynced: true, clockSet: false, uptime: 3600, state: "running", failed: [], release: "2026.12.06-1",
  bootedSlot: "A", primarySlot: "A", slots: [], channel: "stable", lastCheck: null, lastSuccess: null, cpuC: null,
  gpuC: null, boardC: null, fanPwm: null, powerModeId: null, powerModeName: null,
  disks: [{ key: "data", label: "Models and data", disk: { size: 1000, used: 100 } }], nvmePresent: true, dataState: "ready",
  workload: { stack: "chat", apps: ["chat"], state: "running", healthy: true }, rollbacks: [], addresses: [], ...over,
})
const well: NeedsInput = {
  report: report(), release: "2026.12.06-1",
  updates: { check: { offered: "2026.12.06-1" }, installing: false, busy: false },
  backups: { last: { state: "succeeded" } }, full: 0.95,
}

test("nothing while all is well, or while nothing has answered", () => {
  assert.deepEqual(needsOf(well), [])
  assert.deepEqual(needsOf({ ...well, report: null, updates: null, backups: null }), [])
})

test("a passing state isn't counted: starting, shutting down", () => {
  assert.deepEqual(needsOf({ ...well, report: report({ state: "starting" }) }), [])
  assert.deepEqual(needsOf({ ...well, report: report({ state: "stopping" }) }), [])
})

test("each thing the owner has to act on counts once", () => {
  for (const over of [
    { failed: ["patai-workload.service"] },
    { state: "degraded" },
    { disks: [{ key: "data", label: "Models and data", disk: { size: 1000, used: 960 } }] },
    { dataState: "undecided" },
    { nvmePresent: false },
    { workload: { stack: "chat", apps: ["chat"], state: "running", healthy: false } },
  ] as Partial<Report>[]) {
    assert.deepEqual(needsOf({ ...well, report: report(over) }), ["health"], JSON.stringify(over))
  }
  const update = { check: { offered: "2026.12.08-1" }, installing: false, busy: false }
  assert.deepEqual(needsOf({ ...well, updates: update }), ["update"])
  assert.deepEqual(needsOf({ ...well, updates: { ...update, installing: true } }), [])
  assert.deepEqual(needsOf({ ...well, backups: { last: { state: "failed" } } }), ["backup"])
  assert.equal(needsOf({ ...well, updates: update, backups: { last: { state: "failed" } }, report: report({ nvmePresent: false }) }).length, 3)
})
