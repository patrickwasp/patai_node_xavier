// The console: the node's own pages, for owners, in groups (patai_docs design/node-ui/nav-plan.md). This tree is the one
// place that says which pages there are, what each is called, what it holds and what it's under. The side list, a phone's
// /console/, Find a setting and every page's way back read it. Every page keeps its own address.

export type ConsolePage = {
  href: string
  label: string
  /** What the page holds, for "Find a setting". Empty, and it isn't found: it's about something chosen elsewhere. */
  words: string
  /** Other addresses that are this page too, such as its other view. */
  also?: string[]
  /** The hardware it's about, if not every node has it. */
  hardware?: string
  /** Pages of their own under it, each going back to it. */
  pages?: ConsolePage[]
}

export type ConsoleGroup = { title: string; pages: ConsolePage[] }

export const CONSOLE_GROUPS: ConsoleGroup[] = [
  {
    title: "Overview",
    pages: [
      {
        href: "/status/",
        label: "Status",
        words: "health memory disk up needs",
        pages: [
          {
            href: "/status/machine/",
            label: "Machine",
            words: "load processor graphics memory swap temperature fan storage slots",
          },
        ],
      },
      {
        href: "/usage/",
        label: "Usage",
        words: "ai tokens requests images cost outside models people apps",
        pages: [{ href: "/usage/view/", label: "Use", words: "" }],
      },
    ],
  },
  {
    title: "Manage",
    pages: [
      {
        href: "/apps/",
        label: "Apps",
        words: "chat models services api keys versions",
        pages: [{ href: "/apps/outside/", label: "Models from services", words: "openrouter outside services keys" }],
      },
      { href: "/people/", label: "People", words: "owners members passwords roles devices sign out two-step recovery codes" },
      { href: "/access/", label: "Access", words: "api tokens ssh keys" },
    ],
  },
  {
    title: "Maintenance",
    pages: [
      { href: "/updates/", label: "Updates", words: "release channel install upload file rollback history" },
      { href: "/backups/", label: "Backups", words: "backup restore key schedule destination run now" },
      {
        href: "/system/",
        label: "System",
        words: "name rename restart shut down power off",
        pages: [
          { href: "/system/about/", label: "About", words: "release version certificate fingerprint" },
          { href: "/system/network/", label: "Network", words: "ethernet address dhcp static gateway dns port mac" },
          { href: "/system/remote/", label: "Remote access", words: "tailscale away from home vpn" },
          { href: "/system/domain/", label: "Your own name", words: "domain certificate https lets encrypt dns provider" },
          { href: "/system/clock/", label: "Clock", words: "time zone date" },
          { href: "/system/power/", label: "Power mode", words: "watts speed cores maximum", hardware: "power-mode" },
          { href: "/system/disk/", label: "Data disk", words: "nvme storage erase keep" },
          { href: "/system/reset/", label: "Factory reset", words: "erase new owner sell" },
        ],
      },
      {
        href: "/logs/",
        label: "Logs",
        words: "kernel updates audit trail who did what jobs support bundle",
        also: ["/audit/", "/jobs/"],
      },
    ],
  },
]

export const CONSOLE_PAGES = CONSOLE_GROUPS.flatMap((group) => group.pages)

/** The console's list page, on a phone. A desktop goes to Status: the list is beside every page there. */
export const CONSOLE_HOME = "/console/"

/** Everyone's pages, outside the console: the grid and Account. */
const EVERYONES: ConsolePage[] = [
  {
    href: "/account/",
    label: "Account",
    words: "",
    pages: [{ href: "/account/two-step/", label: "Two-step sign-in", words: "" }],
  },
]

/** A path as the tree has it, with its slash at the end. */
const slashed = (path: string) => (path.endsWith("/") ? path : `${path}/`)

/** Whether a path is one of the console's (everything but the grid and Account). */
export function inConsole(path: string): boolean {
  const at = slashed(path)
  return at !== "/" && !EVERYONES.some((page) => at.startsWith(page.href))
}

/** The console page a path belongs to: the one marked in the side list. */
export function consolePageOf(path: string): ConsolePage | null {
  const at = slashed(path)
  return CONSOLE_PAGES.find((page) => at.startsWith(page.href) || page.also?.includes(at)) ?? null
}

/** The page a path goes back to: the nearest above it. One in the side list has none. */
export function parentOf(path: string): { href: string; label: string } | null {
  const at = slashed(path)
  const above = [...CONSOLE_PAGES, ...EVERYONES]
    .flatMap((page) => [page, ...(page.pages ?? [])])
    .filter((page) => at !== page.href && at.startsWith(page.href))
    .sort((a, b) => b.href.length - a.href.length)[0]
  return above ? { href: above.href, label: above.label } : null
}

const wordsOf = (text: string) => text.toLowerCase().split(/[^a-z0-9]+/).filter(Boolean)

/** The groups with only the pages where every word typed starts a word of their name or of what they hold, those under
 * another page too. Empty groups go. With nothing typed, the pages of the list. A page about hardware this node hasn't
 * got isn't found. */
export function findPages(query: string, has: (hardware: string) => boolean = () => true): ConsoleGroup[] {
  const wanted = wordsOf(query)
  if (wanted.length === 0) return CONSOLE_GROUPS
  const matches = (page: ConsolePage) => {
    if (!page.words || (page.hardware && !has(page.hardware))) return false
    const hay = wordsOf(`${page.label} ${page.words}`)
    return wanted.every((word) => hay.some((have) => have.startsWith(word)))
  }
  return CONSOLE_GROUPS.map((group) => ({
    ...group,
    pages: group.pages.flatMap((page) => [page, ...(page.pages ?? [])]).filter(matches),
  })).filter((group) => group.pages.length > 0)
}
