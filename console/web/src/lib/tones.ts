// Colour only for a state, always with an icon and words (patai_docs design/README.md, Colour).
import CircleCheck from "@lucide/svelte/icons/circle-check"
import CircleQuestionMark from "@lucide/svelte/icons/circle-question-mark"
import OctagonX from "@lucide/svelte/icons/octagon-x"
import TriangleAlert from "@lucide/svelte/icons/triangle-exclamation-point"

import type { Level } from "./health.ts"

export const tones: Record<Level, { icon: typeof CircleCheck; box: string; solid: string; text: string }> = {
	good: { icon: CircleCheck, box: "border-good/40 bg-good/10", solid: "bg-good text-background", text: "text-good-text" },
	warn: { icon: TriangleAlert, box: "border-warn/50 bg-warn/10", solid: "bg-warn text-background", text: "text-warn-text" },
	bad: {
		icon: OctagonX,
		box: "border-destructive/50 bg-destructive/10",
		solid: "bg-destructive text-background",
		text: "text-destructive",
	},
	unknown: {
		icon: CircleQuestionMark,
		box: "border-border bg-card",
		solid: "bg-muted-foreground text-background",
		text: "text-muted-foreground",
	},
}
