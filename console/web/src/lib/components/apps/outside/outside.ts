// Models from services (docs/apps.md): chat models of outside services an owner adds with a key, for the apps they
// choose. The key goes to the unit and is never shown again.

export type Fit = "good" | "unknown" | "no-tools" | "not-chat"
export const FITS: Fit[] = ["good", "unknown", "no-tools", "not-chat"]

/** A service's model as the unit describes it: what it takes and gives, its effort levels, its price a million tokens,
 * and whether it suits patai. */
export type Model = {
	id: string
	name: string
	maker?: string
	context?: number
	max_output?: number
	input: string[]
	output: string[]
	tools: boolean | null
	reasoning: boolean | null
	efforts?: string[]
	default_effort?: string
	intelligence?: number
	deprecated?: boolean
	price_in?: number
	price_out?: number
	created?: number
	fit: Fit
}

/** What Chat may send a service (patai_chat docs/outside-data.md): Like this node, or the kinds of data each person can
 * turn on for themselves, none of which is only the chat. */
export type Data = "node" | string[]
export type Service = { id: string; kind: string; title: string; base: string; has_key: boolean; models: Model[]; data: Data }
export type Outside = { providers: Service[]; apps: string[] }

/** What removing a service asks (Patrick's decision 3, 2026-12-07: one plain dialog naming what happens, no password,
 * as a service can be added again): its name, and that its key goes, when it has one. */
export function removeWords(service: Pick<Service, "title" | "has_key">): { title: string; text: string | null } {
	return { title: `Remove ${service.title}?`, text: service.has_key ? "Its key goes with it." : null }
}

export const DATA_KINDS = [
	{ value: "about", label: "About you", hint: "Their name and what they wrote about themselves" },
	{ value: "memories", label: "Memories", hint: "What patai remembers about them" },
	{ value: "project", label: "Project", hint: "A project's instructions and files" },
	{ value: "connectors", label: "Connectors", hint: "Gmail and the others each person adds" },
	{ value: "computer", label: "Computer", hint: "The chat's computer, and what's on it" },
]

/** What a service may have, in a few words. */
export function dataWords(data: Data): string {
	if (data === "node") return "Like this node"
	if (data.length === 0) return "Only the chat"
	return `The chat, and ${DATA_KINDS.filter((kind) => data.includes(kind.value))
		.map((kind) => kind.label)
		.join(", ")} if each person allows it`
}

export const KINDS = [
	{ value: "openrouter", label: "OpenRouter", hint: "Many services' models with one key." },
	{ value: "openai", label: "OpenAI", hint: "" },
	{ value: "anthropic", label: "Anthropic", hint: "" },
	{ value: "custom", label: "Other", hint: "Any service that answers as OpenAI's does." },
]

export const slug = (text: string) =>
	text
		.toLowerCase()
		.replace(/[^a-z0-9]+/g, "-")
		.replace(/^-+|-+$/g, "")
		.slice(0, 30) || "service"

export const FIT: Record<Fit, string> = {
	good: "Fits",
	unknown: "Not known",
	"no-tools": "No tools",
	"not-chat": "Not chat",
}

export const INPUTS: Record<string, string> = { image: "Images", file: "Files", audio: "Audio", video: "Video" }

export const tokens = (n: number) =>
	n >= 1_000_000 ? `${Math.round(n / 100_000) / 10}M` : n >= 1000 ? `${Math.round(n / 1000)}K` : String(n)

export const dollars = (n: number | undefined) =>
	n === undefined ? "" : n === 0 ? "Free" : `$${n < 10 ? n.toFixed(2) : n.toFixed(0)}`
