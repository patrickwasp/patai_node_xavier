import { test } from "node:test"
import assert from "node:assert/strict"

import { CONSOLE_GROUPS, consolePageOf, findPages, inConsole } from "./console.ts"

test("Status is the console's first page", () => {
  assert.equal(CONSOLE_GROUPS[0][0].href, "/status/")
})

test("the grid and Account are everyone's; the rest is the console", () => {
  assert.equal(inConsole("/"), false)
  assert.equal(inConsole("/account"), false)
  assert.equal(inConsole("/account/two-step"), false)
  for (const path of ["/status", "/console", "/apps/chat", "/audit", "/backups"]) assert.equal(inConsole(path), true)
})

test("a path belongs to its page, sub-pages and views included", () => {
  assert.equal(consolePageOf("/backups")?.label, "Backups")
  assert.equal(consolePageOf("/apps/chat")?.label, "Apps")
  assert.equal(consolePageOf("/apps/chat/models/llama-cpp")?.label, "Apps")
  assert.equal(consolePageOf("/apps/outside")?.label, "Apps")
  assert.equal(consolePageOf("/audit")?.label, "Logs")
  assert.equal(consolePageOf("/console"), null)
})

test("Find a setting matches names and what a page holds, every word", () => {
  const labels = (query: string) => findPages(query).flat().map((page) => page.label)
  assert.equal(findPages("").length, CONSOLE_GROUPS.length)
  assert.deepEqual(labels("back"), ["Backups"])
  assert.deepEqual(labels("SSH"), ["Access"])
  assert.deepEqual(labels("factory reset"), ["System"])
  assert.deepEqual(labels("api keys"), ["Apps", "Access"])
  assert.deepEqual(labels("openrouter"), ["Apps"])
  assert.deepEqual(labels("nothing like this"), [])
})
