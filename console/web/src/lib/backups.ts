// What the Backups page reads (GET /api/v1/backups, console/internal/api/backups.go), and its words for it.
import { bytes } from "./format.ts"
import type { Job } from "./types.ts"

export type Kind = "disk" | "smb" | "sftp" | "webdav" | "s3"

export type Destination = {
  kind: Kind
  folder: string
  endpoint?: string
  region?: string
  bucket?: string
  access_key?: string
  path_style?: boolean
  host?: string
  share?: string
  domain?: string
  user?: string
  host_key?: string
  unit_key?: boolean
  url?: string
  disk?: string
  disk_name?: string
  has_secret: boolean
}

export type Filesystem = { id: string; label?: string; type: string; size: number; usable: boolean; why?: string }
export type Disk = { device: string; model?: string; transport?: string; size: number; filesystems: Filesystem[] | null }

export const KINDS: { value: Kind; label: string; hint: string }[] = [
  { value: "disk", label: "Disk", hint: "A USB drive plugged into the node" },
  { value: "smb", label: "Shared folder", hint: "SMB: Synology, QNAP, Windows, macOS" },
  { value: "sftp", label: "SFTP", hint: "A server over SSH, a Hetzner Storage Box" },
  { value: "webdav", label: "WebDAV", hint: "Nextcloud, ownCloud, a NAS, pCloud, Koofr" },
  { value: "s3", label: "Bucket", hint: "S3: Amazon, Backblaze B2, Cloudflare R2, Wasabi" },
]

export function kindLabel(kind?: Kind): string {
  return KINDS.find((k) => k.value === kind)?.label ?? "Destination"
}

export type Schedule = {
  on: boolean
  at: string
  zone: string
  keep_days: number
  keep_weeks: number
  keep_months: number
}

export type Running = { job: number; phase: string; bytes: number; size?: number }

export type Backups = {
  key: { id: string; made: string } | null
  destination: Destination | null
  where?: string
  ssh_key?: string
  schedule: Schedule
  next: string | null
  running: Running | null
  pending_key: boolean
  last: Job | null
  last_good: string | null
  restored: { unit?: string; created?: string; asked?: string; platform?: string; skipped?: string[] | null } | null
}

export type Listed = {
  name: string
  created: string
  unit?: string
  release?: string
  key_id?: string
  size: number
  contents?: number
  this_unit: boolean
  this_key: boolean
  record: boolean
  /** Made by the schedule, which prunes only those. */
  scheduled: boolean
}

/** A new backup key, shown once. */
export type MadeKey = { secret: string; id: string; unit: string }

/** An SFTP server's key, as the node found it, for the owner to check. */
export type Scanned = { host: string; host_key: string; fingerprint: string }

export const PHASES: Record<string, string> = {
  gathering: "Copying the node's state",
  sending: "Sending",
  fetching: "Fetching",
  checking: "Checking",
  restoring: "Restoring",
}

export function browserZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC"
  } catch {
    return "UTC"
  }
}

/** The key's file, to keep it with how to use it without a node. */
export function keyFile(made: MadeKey): string {
  return [
    `# patai backup key for ${made.unit}, key ${made.id}, made ${new Date().toISOString().slice(0, 10)}`,
    "# It opens this node's backups, on any node. Nobody else has it, and the node keeps none of it.",
    "# Keep it in a password manager, and a copy away from the node. Lost, the backups can't be opened.",
    "# Without a node: age -d -i <this file> <backup> | zstd -d | tar -x",
    made.secret,
    "",
  ].join("\n")
}

export function diskName(d: Disk, f?: Filesystem): string {
  const name = [f?.label, d.model].filter(Boolean).join(", ") || d.device
  return `${name} (${bytes(f?.size ?? d.size)})`
}
