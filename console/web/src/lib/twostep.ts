// Two-step sign-in (patai_docs notes/two-step.md), as Patrick chose it on 2026-12-08: layout 1 of the mocks
// (design/node-ui/tools/twostep-mock). What the sign-in page, Account and People share (components/twostep/).

/** A started authenticator: its key, and the otpauth link apps read from a QR. */
export type Started = { secret: string; uri: string }

/** The key as authenticator apps show it, in fours. */
export const grouped = (secret: string) => secret.replace(/(.{4})/g, "$1 ").trim()

export const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`

/** A person's two-step sign-in in a few words, for People. */
export function twoStepWords(two: { authenticator: boolean; passkeys: number } | undefined): string {
	if (!two || (!two.authenticator && two.passkeys === 0)) return "Off"
	return [two.authenticator && "Authenticator", two.passkeys > 0 && plural(two.passkeys, "passkey", "passkeys")]
		.filter(Boolean)
		.join(", ")
}

type Uqr = typeof import("uqr")
let uqr: Uqr | null = null

/** uqr, imported the first time a QR is about to show. Awaited before a QR shows, it's drawn with the rest. */
export async function loadQr(): Promise<Uqr> {
	uqr ??= await import("uqr")
	return uqr
}

/** uqr if it's in already. */
export const qrNow = (): Uqr | null => uqr

/** A QR as one SVG path of its dark modules, with two modules of quiet zone around them. */
export function qrPath(encoder: Uqr, text: string): { d: string; size: number } {
	const { data, size } = encoder.encode(text, { ecc: "M", border: 0 })
	let d = ""
	for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) if (data[y]?.[x]) d += `M${x + 2} ${y + 2}h1v1h-1z`
	return { d, size: size + 4 }
}
