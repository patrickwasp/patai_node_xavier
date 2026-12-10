// The console's way around (patai_docs design/node-ui/plan.md, step 4, layout 2): on a desktop its pages in a list down
// the side of every console page; on a phone that list is the console's first page, and each page has a back arrow.
import Activity from "@lucide/svelte/icons/activity"
import ArrowDownToLine from "@lucide/svelte/icons/arrow-down-to-line"
import Boxes from "@lucide/svelte/icons/boxes"
import ChartColumn from "@lucide/svelte/icons/chart-column"
import DatabaseBackup from "@lucide/svelte/icons/database-backup"
import KeyRound from "@lucide/svelte/icons/key-round"
import ScrollText from "@lucide/svelte/icons/scroll-text"
import Server from "@lucide/svelte/icons/server"
import Users from "@lucide/svelte/icons/users"

import { CONSOLE_HOME } from "./console.ts"

export const ICONS: Record<string, typeof Activity> = {
	"/status/": Activity,
	"/people/": Users,
	"/apps/": Boxes,
	"/usage/": ChartColumn,
	"/access/": KeyRound,
	"/updates/": ArrowDownToLine,
	"/backups/": DatabaseBackup,
	"/system/": Server,
	"/logs/": ScrollText,
}

/** Wide enough for the list beside the page: Tailwind's md. */
export const WIDE = "(min-width: 48rem)"

/** Where Console goes: Status on a desktop, where the list is beside it; the list itself on a phone. */
export function consoleEntry(): string {
	return window.matchMedia(WIDE).matches ? "/status/" : CONSOLE_HOME
}
