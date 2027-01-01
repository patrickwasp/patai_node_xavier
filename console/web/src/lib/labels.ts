import { capitalise } from "./format.ts"
import type { AuditEntry, Job, NetworkSetting } from "./types.ts"

export const ROLES = [
  { value: "member", label: "Member", hint: "Uses their apps." },
  { value: "owner", label: "Owner", hint: "Also runs the node and manages people." },
]

export const SCOPES = [
  { value: "viewer", label: "Viewer", hint: "Reads the node's status." },
  { value: "operator", label: "Operator", hint: "Also starts and stops apps and restarts the node." },
  { value: "audit", label: "Audit", hint: "Reads everyone's sign-ins, devices and addresses. Runs out in 90 days unless you set days." },
]

/** Who did something, in the trail or a job: people are written by id and named from People while they're here
 * (patai_docs notes/people.md, decision 12). */
export function actorLabel(actor: string, name?: string): string {
  if (name) return name
  if (actor === "node" || actor === "schedule" || actor === "restore") return "The node"
  if (actor.startsWith("app:")) return appTitle(actor.slice(4))
  if (actor.startsWith("token:")) return `Token ${actor.slice(6)}`
  if (actor === "root") return "root"
  return "Someone"
}

export function roleLabel(role: string): string {
  if (role === "key") return "API key"
  return ROLES.find((item) => item.value === role)?.label ?? SCOPES.find((item) => item.value === role)?.label ?? role
}

// Apps by their titles, for jobs and the report, which name them. The Apps page has them from the manifests.
const APP_TITLES: Record<string, string> = {
  "ai-api": "AI API",
  // The gateway's refusals, which can't say whose API it was.
  api: "AI API",
  chat: "Chat",
  console: "Console",
}

export function appTitle(app: string): string {
  return APP_TITLES[app] ?? app
}

/** The model in a job's target, app/model. */
function modelOf(target: string): string {
  return target.slice(target.indexOf("/") + 1)
}

export function jobTitle(job: Pick<Job, "kind" | "target">): string {
  switch (job.kind) {
    case "reboot":
      return "Restart the node"
    case "workload-start":
      return `Turn on ${appTitle(job.target)}`
    case "workload-stop":
      return `Turn off ${appTitle(job.target)}`
    case "workload-fetch":
      return `Download ${appTitle(job.target)}`
    case "workload-fetch-cancel":
      return `Stop downloading ${appTitle(job.target)}`
    case "app-api-on":
      return `Turn on ${modelOf(job.target)}`
    case "app-api-off":
      return `Turn off ${modelOf(job.target)}`
    case "model-use":
      return `Use ${modelOf(job.target)}`
    case "model-fetch":
      return `Download ${modelOf(job.target)}`
    case "model-remove":
      return `Remove ${modelOf(job.target)}`
    case "disk-keep":
      return "Keep the disk from before"
    case "disk-erase":
      return "Erase the disk"
    case "update-check":
      return "Check for updates"
    case "update-install":
      return `Install ${job.target}`
    case "update-upload":
      return `Install ${job.target} from a file`
    case "rename":
      return `Rename the node ${job.target}`
    case "shutdown":
      return "Shut the node down"
    case "backup":
      return job.target === "scheduled" ? "Scheduled backup" : "Back up"
    case "backup-check":
      return "Check a backup"
    case "restore":
      return "Restore a backup"
  }
  return job.target ? `${job.kind} ${job.target}` : job.kind
}

export function jobState(state: Job["state"]): string {
  switch (state) {
    case "queued":
      return "Waiting"
    case "running":
      return "In progress"
    case "succeeded":
      return "Done"
    case "failed":
      return "Failed"
  }
  return state
}

export function installState(state: string): string {
  switch (state) {
    case "ok":
      return "Installed"
    case "failed":
      return "Failed"
    case "running":
      return "In progress"
  }
  return state
}

export function installSource(source: string): string {
  switch (source) {
    case "automatic":
      return "By itself"
    case "channel":
      return "From the channel"
    case "file":
      return "From a file"
  }
  return source
}

const AUDIT_ACTIONS: Record<string, string> = {
  claim: "Claimed the node",
  "create-token": "Added an API token",
  "delete-token": "Removed an API token or key",
  "create-key": "Added an API key",
  "key-limits": "Changed an API key's limits",
  reboot: "Restarted the node",
  "workload-start": "Turned an app on",
  "workload-stop": "Turned an app off",
  "workload-fetch": "Downloaded an app",
  "workload-fetch-cancel": "Stopped a download",
  "app-api-on": "Turned an API on",
  "app-api-off": "Turned an API off",
  "model-use": "Chose a model",
  "model-fetch": "Downloaded a model",
  "model-remove": "Removed a model",
  "model-add": "Added a model from an address",
  "model-upload": "Uploaded a model",
  "model-ask": "Asked for another model",
  "model-give-back": "Went back to the chosen model",
  "outside-service": "Changed a service with models",
  "outside-service-data": "Changed what a service can have",
  "outside-service-remove": "Removed a service with models",
  "outside-models": "Chose a service's models",
  "outside-apps": "Changed who can use services' models",
  "disk-keep": "Kept the disk from before",
  "disk-erase": "Erased the disk",
  "factory-reset": "Started a factory reset",
  "add-ssh-key": "Added an SSH key",
  "remove-ssh-key": "Removed an SSH key",
  "update-check": "Checked for updates",
  "update-install": "Installed an update",
  "update-upload": "Installed an update from a file",
  "update-file": "Sent an update file",
  "update-settings": "Changed the update channel",
  "network-try": "Tried a network change",
  "network-keep": "Kept a network change",
  "network-undo": "Undid a network change",
  "clock-set": "Set the clock",
  "power-mode": "Changed the power mode",
  rename: "Renamed the node",
  shutdown: "Shut the node down",
  "certificate-set": "Put a certificate in use",
  "certificate-remove": "Removed the certificate",
  "support-bundle": "Made a support bundle",
  backup: "Started a backup",
  "backup-check": "Checked a backup",
  // Only one that failed is still here: a restore brings back the trail of its backup.
  restore: "Started a restore",
  restored: "Restored a backup",
  "backup-key": "Changed the backup key",
  "backup-destination": "Changed where backups go",
  "backup-schedule": "Changed the backup schedule",
  "backup-disk-format": "Erased a disk for backups",
  "domain-set": "Set the node's own name",
  "domain-remove": "Removed the node's own name",
  "night-model": "Changed the model at night",
  "service-settings": "Changed an app's settings",
  "service-secret": "Changed an app's key",
  "tailscale-login": "Signed in to Tailscale",
  "tailscale-logout": "Signed out of Tailscale",
  "tailscale-on": "Turned Tailscale on",
  "tailscale-off": "Turned Tailscale off",
  "tailscale-settings": "Changed Tailscale's settings",
  zone: "Changed the time zone",
}

const AUDIT_REFUSED: Record<string, string> = {
  claim: "Tried to claim the node",
  "sign-in": "Tried to sign in",
  refused: "Was refused",
  "update-file": "Sent a file that wasn't a good update",
}

const ACCOUNT_ACTIONS: Record<string, string> = {
  "sign-in": "Signed in",
  "sign-out": "Signed out",
  code: "Showed a sign-in code",
  "person-add": "Added a person",
  "person-remove": "Removed a person",
  "person-rename": "Account renamed",
  "person-role": "Role changed",
  "person-apps": "Apps changed",
  "password-reset": "Password reset",
  "password-change": "Changed their password",
  "key-use": "Used a key",
  "two-step": "Two-step sign-in",
}

const HOWS: Record<string, string> = {
  password: "Password",
  "password and code": "Password and code",
  "password and recovery code": "Password and recovery code",
  passkey: "Passkey",
  "recovery code": "Recovery code",
  "recovery code and code": "Recovery code and code",
  "recovery codes": "Two recovery codes",
  claim: "Claiming the node",
  "connect code": "Connect phone code",
  "set-up code": "Set-up code",
}

/** How a session signed in, in a few words. */
export function howLabel(how: string | undefined): string {
  return how ? (HOWS[how] ?? how) : ""
}

// Done, or under way. Anything else a result says is why it was refused.
const DONE = new Set(["ok", "queued", "started", "restarting", "set", "removed"])

/** Whether the node refused it, or it failed. A change of settings has the new ones as its result. */
export function auditRefused(entry: Pick<AuditEntry, "action" | "result">): boolean {
  return !DONE.has(entry.result) && entry.action !== "service-settings"
}

// What an account entry is about, where its own words don't read as one.
const ACCOUNT_TARGETS: Record<string, string> = {
  // Whom it was has a column of its own.
  self: "",
  "new password": "After a new password",
  "from devices": "From their devices",
  "unused 30 days": "Unused for 30 days",
  "recovery code for a code": "Recovery code for a code",
  "connect shown": "Connect phone",
  "connect run out": "Connect phone, which ran out",
  "set-up shown": "Set-up code",
  "set-up run out": "Set-up code, which ran out",
  "reset-owner": "By a command on the node",
  "required of off": "No longer required",
  "required of owners": "Required of owners",
  "required of everyone": "Required of everyone",
}

/** What it was done to, or how: a name as the node has it, or for an account, in words. */
export function auditTarget(entry: Pick<AuditEntry, "kind" | "action" | "target" | "app">): string {
  const { kind, action, target, app } = entry
  if (kind !== "account") return target
  if (target === "app") return appTitle(app)
  if (action === "person-apps") return target.split(",").map(appTitle).join(", ")
  return ACCOUNT_TARGETS[target] ?? HOWS[target] ?? capitalise(roleLabel(target))
}

export function auditAction(action: string, refused: boolean): string {
  return (refused ? AUDIT_REFUSED[action] : undefined) ?? ACCOUNT_ACTIONS[action] ?? AUDIT_ACTIONS[action] ?? action
}

const WAYS: Record<string, string> = { lan: "LAN", tailnet: "Tailscale", domain: "Own name", relay: "patai.ca", unit: "Node" }

export function wayLabel(way: string): string {
  return WAYS[way] ?? way
}

const POWER_MODES: Record<string, string> = {
  MAXN: "Maximum",
  MODE_10W: "10 W",
  MODE_15W: "15 W",
  MODE_30W_ALL: "30 W, all cores",
  MODE_30W_6CORE: "30 W, 6 cores",
  MODE_30W_4CORE: "30 W, 4 cores",
  MODE_30W_2CORE: "30 W, 2 cores",
  MODE_15W_DESKTOP: "15 W desktop",
}

export function powerLabel(name: string): string {
  return POWER_MODES[name] ?? name
}

/** A port's setting in a line: "Automatic", or "Fixed: 192.168.1.20/24 via 192.168.1.1". */
export function networkSummary(setting: NetworkSetting): string {
  let words = setting.mode === "static" ? `Fixed: ${setting.address}` : "Automatic"
  if (setting.mode === "static" && setting.gateway) words += ` via ${setting.gateway}`
  if (setting.dns.length > 0) words += `, DNS ${setting.dns.join(" ")}`
  return words
}

const LOG_SOURCES: Record<string, { label: string; hint: string }> = {
  all: { label: "Everything", hint: "The whole journal, less sign-ins." },
  kernel: { label: "Kernel", hint: "Hardware, drivers, memory and storage." },
  console: { label: "Console", hint: "The console, its helper, the report and the screen." },
  updates: { label: "Updates", hint: "Checking for and installing updates, and why one went back." },
  workloads: { label: "Apps", hint: "Turning apps on and off, downloads, the data disk and Docker." },
  network: { label: "Network and clock", hint: "Addresses, the firewall, DNS and time servers." },
  power: { label: "Power and temperature", hint: "The power mode, the fan and the thermal log." },
  "sign-ins": {
    label: "Sign-ins",
    hint: "Who signed in over SSH, and what they ran with sudo. Only owners see these, and they're never in a support bundle.",
  },
  output: {
    label: "App output",
    hint: "What the app printed since it was started. It can include what people sent it, so it's never in a support bundle.",
  },
}

/** Whether there's such a log, for a link that names one. */
export const isLogSource = (id: string) => Object.hasOwn(LOG_SOURCES, id)

export function logSource(id: string): { label: string; hint: string } {
  return LOG_SOURCES[id] ?? { label: id, hint: "" }
}
