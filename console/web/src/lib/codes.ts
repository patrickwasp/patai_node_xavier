// Recovery codes saved as a file: named for the node, whatever address the page was reached at.

/** The file's name: the node's name, made safe for a file's name. */
export function codesFileName(node: string | undefined): string {
	const safe = (node ?? "")
		.trim()
		.replace(/[^A-Za-z0-9._-]+/g, "-")
		.replace(/^[-.]+|[-.]+$/g, "")
	return `${safe || "patai"}-recovery-codes.txt`
}

/** What's in it. */
export function codesFile(node: string | undefined, codes: string[]): string {
	return [
		`Recovery codes for ${node || "this node"}`,
		"",
		"Each code works once, in place of your password or a two-step code.",
		"Keep them somewhere safe. The node can't show them again.",
		"",
		codes.join("\n"),
		"",
	].join("\n")
}
