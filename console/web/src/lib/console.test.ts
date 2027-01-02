import { test } from "node:test"
import assert from "node:assert/strict"

import { CONSOLE_GROUPS, CONSOLE_PAGES, consolePageOf, findPages, inConsole, parentOf } from "./console.ts"

test("Status is the console's first page", () => {
  assert.equal(CONSOLE_GROUPS[0].pages[0].href, "/status/")
})

test("the grid and Account are everyone's; the rest is the console", () => {
  for (const path of ["/", "/account", "/account/", "/account/two-step"]) assert.equal(inConsole(path), false, path)
  for (const path of ["/status", "/console", "/apps/chat", "/audit", "/backups/"]) assert.equal(inConsole(path), true, path)
})

test("a path belongs to its page, sub-pages and views included", () => {
  assert.equal(consolePageOf("/backups")?.label, "Backups")
  assert.equal(consolePageOf("/apps/chat")?.label, "Apps")
  assert.equal(consolePageOf("/apps/chat/models/llama-cpp")?.label, "Apps")
  assert.equal(consolePageOf("/system/network/lan1")?.label, "System")
  assert.equal(consolePageOf("/usage/view")?.label, "Usage")
  assert.equal(consolePageOf("/audit")?.label, "Logs")
  assert.equal(consolePageOf("/console"), null)
})

test("a page goes back to the nearest page above it, and one in the list to none", () => {
  for (const page of CONSOLE_PAGES) assert.equal(parentOf(page.href), null, page.href)
  assert.equal(parentOf("/audit"), null)
  assert.equal(parentOf("/account"), null)
  assert.deepEqual(parentOf("/usage/view"), { href: "/usage/", label: "Usage" })
  assert.deepEqual(parentOf("/system/clock/"), { href: "/system/", label: "System" })
  assert.deepEqual(parentOf("/system/network/lan1"), { href: "/system/network/", label: "Network" })
  assert.deepEqual(parentOf("/apps/chat"), { href: "/apps/", label: "Apps" })
  assert.deepEqual(parentOf("/account/two-step"), { href: "/account/", label: "Account" })
})

test("every page under another has an address under it", () => {
  for (const page of CONSOLE_PAGES) for (const sub of page.pages ?? []) assert.ok(sub.href.startsWith(page.href), sub.href)
})

test("Find a setting matches names and what a page holds, every word, pages under others too", () => {
  const labels = (query: string) => findPages(query).flatMap((group) => group.pages.map((page) => page.label))
  assert.equal(findPages("").length, CONSOLE_GROUPS.length)
  assert.deepEqual(labels("back"), ["Backups"])
  assert.deepEqual(labels("SSH"), ["Access"])
  assert.deepEqual(labels("factory reset"), ["Factory reset"])
  assert.deepEqual(labels("time zone"), ["Clock"])
  assert.deepEqual(labels("tailscale"), ["Remote access"])
  assert.deepEqual(labels("openrouter"), ["Models from services"])
  assert.deepEqual(labels("nothing like this"), [])
  assert.deepEqual(labels("power mode"), ["Power mode"])
  assert.deepEqual(findPages("power mode", () => false), [])
})
