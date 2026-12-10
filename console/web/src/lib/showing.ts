// What a part asked for when it opens shows: what came, or that it's on its way, or what went wrong, never a spinner
// under an error.

export type Showing = "data" | "loading" | "failed"

export function showing(r: { data: unknown; error: string | null }): Showing {
	if (r.data !== undefined) return "data"
	return r.error ? "failed" : "loading"
}
