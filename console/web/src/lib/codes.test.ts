import assert from "node:assert/strict"
import { test } from "node:test"

import { codesFile, codesFileName } from "./codes.ts"

test("the file is named for the node, not the address the page was reached at", () => {
	assert.equal(codesFileName("patai-demo"), "patai-demo-recovery-codes.txt")
	assert.equal(codesFileName("Ada's node"), "Ada-s-node-recovery-codes.txt")
	assert.equal(codesFileName(""), "patai-recovery-codes.txt")
	assert.equal(codesFileName(undefined), "patai-recovery-codes.txt")
	assert.equal(codesFileName("../.."), "patai-recovery-codes.txt")
})

test("the file says whose codes they are, one to a line", () => {
	const text = codesFile("patai-demo", ["aaaa-bbbb", "cccc-dddd"])
	assert.ok(text.startsWith("Recovery codes for patai-demo\n"))
	assert.ok(text.includes("\naaaa-bbbb\ncccc-dddd\n"))
})
