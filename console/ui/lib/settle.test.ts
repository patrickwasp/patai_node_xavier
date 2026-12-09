import assert from "node:assert/strict"
import { test } from "node:test"

import { inFlightNow, settled, track } from "./settle.ts"

const later = <T>(ms: number, value: T) => new Promise<T>((resolve) => setTimeout(() => resolve(value), ms))

test("a page with nothing to wait for shows after the quiet moment", async () => {
  const start = Date.now()
  await settled({ quietMs: 20, mostMs: 1000 })
  assert.ok(Date.now() - start < 200)
})

test("it waits for a request, and for one a part starts once the first is in", async () => {
  const start = Date.now()
  void track(later(60, "page")).then(() => track(later(60, "part")))
  await settled({ quietMs: 30, mostMs: 2000 })
  assert.ok(Date.now() - start >= 120, "both requests were waited for")
  assert.equal(inFlightNow(), 0)
})

test("a request that hangs doesn't hide the page past the most it waits", async () => {
  const hanging = track(new Promise(() => {}))
  const start = Date.now()
  await settled({ quietMs: 20, mostMs: 150 })
  const took = Date.now() - start
  assert.ok(took >= 150 && took < 400, `took ${took} ms`)
  void hanging
})

test("a failed request counts as in", async () => {
  const before = inFlightNow()
  await assert.rejects(track(Promise.reject(new Error("no"))))
  assert.equal(inFlightNow(), before)
})
