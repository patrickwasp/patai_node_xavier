// The console: the node's own pages, for owners (patai_docs design/node-ui/plan.md, step 4, layout 2). Status first,
// then a few groups: who and what uses the node, keeping it safe, the machine. On a desktop they're a list down the
// side; on a phone the list is the console's first page, /console/. Every page keeps its own address.

export type ConsolePage = {
  href: string
  label: string
  /** What the page holds, for "Find a setting". */
  words: string
  /** Other addresses that are part of this page. */
  also?: string[]
  /** Every address under it is part of it too, such as an app's page, /apps/chat/. */
  under?: boolean
}

export const CONSOLE_GROUPS: ConsolePage[][] = [
  [{ href: "/status/", label: "Status", words: "health load memory temperature storage disk release" }],
  [
    { href: "/people/", label: "People", words: "owners members passwords roles devices sign out recovery codes" },
    { href: "/apps/", label: "Apps", words: "chat models services api keys outside openrouter versions", under: true },
    {
      href: "/usage/",
      label: "Usage",
      words: "ai tokens requests images cost outside models people apps time zone",
      also: ["/usage/view"],
    },
    { href: "/access/", label: "Access", words: "tokens api keys ssh keys" },
  ],
  [
    { href: "/updates/", label: "Updates", words: "release channel install upload slots rollback" },
    { href: "/backups/", label: "Backups", words: "backup restore key schedule destination run now" },
  ],
  [
    {
      href: "/system/",
      label: "System",
      words: "name network address power mode clock time certificate domain tailscale disk restart shut down factory reset",
    },
    { href: "/logs/", label: "Logs", words: "kernel updates audit trail who did what", also: ["/audit"] },
  ],
]

export const CONSOLE_PAGES = CONSOLE_GROUPS.flat()

/** The console's list page, on a phone. A desktop goes to Status: the list is beside every page there. */
export const CONSOLE_HOME = "/console/"

/** Addresses outside the console: the grid and Account, which are everyone's. */
const EVERYONES = new Set(["/", "/account", "/account/two-step"])

/** Whether a path, without its trailing slash, is one of the console's (everything but the grid and Account). */
export function inConsole(path: string): boolean {
  return !EVERYONES.has(path)
}

/** The console page a path, without its trailing slash, belongs to. */
export function consolePageOf(path: string): ConsolePage | null {
  return (
    CONSOLE_PAGES.find(
      (page) =>
        page.href.slice(0, -1) === path || page.also?.includes(path) || (page.under && path.startsWith(page.href)),
    ) ?? null
  )
}

const wordsOf = (text: string) => text.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean)

/** The groups with only the pages where every word typed starts a word of their name or of what they hold. Empty
 * groups go. */
export function findPages(query: string): ConsolePage[][] {
  const wanted = wordsOf(query)
  if (wanted.length === 0) return CONSOLE_GROUPS
  const matches = (page: ConsolePage) => {
    const hay = wordsOf(`${page.label} ${page.words}`)
    return wanted.every((word) => hay.some((have) => have.startsWith(word)))
  }
  return CONSOLE_GROUPS.map((group) => group.filter(matches)).filter((group) => group.length > 0)
}
