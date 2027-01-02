// What the API sends, from console/internal/api and console/internal/store.

export type Identity = {
  product?: string
  name: string
  release: string
  api_versions?: string[]
  state: "unclaimed" | "claimed" | "unclaimable" | "recovery"
  fault?: string
  fingerprint?: string
  /** What this kind of node has that not every one does, such as power-mode (console/internal/target). */
  hardware?: string[]
}

export type Session = {
  name: string
  username: string
  id: string
  display_name: string
  role: string
  kind: string
  must_change_password: boolean
  /** Owners require two-step sign-in of them and they haven't set it up: the sign-in page does that first. */
  two_step_setup?: boolean
}

/** Someone on the node (patai_docs notes/people.md). */
export type Person = {
  id: string
  username: string
  name: string
  role: "owner" | "member"
  apps: string[]
  must_change_password: boolean
  created_at: string
  last_seen: string | null
}

/** An app an owner can give someone, and where its pages are. */
/** An app a person can have: where its pages are, at every name the node has, its picture for the grid, and whether its
 * pages are there now (GET /_patai/api/me). */
export type AppRef = { name: string; title: string; port?: string; icon?: string; on?: boolean }

/** A sign-in: a browser at one of the node's names, or a phone. */
export type Device = {
  id: number
  kind: "browser" | "phone"
  device: string
  address: string
  way: string
  apps: string[]
  created_at: string
  used_at: string
  /** How it signed in: "password", "password and code", "password and recovery code", "passkey". */
  how?: string
}

/** A passkey: where it works (the name it was made at), what made it, when. */
export type Passkey = { id: number; name: string; device: string; created_at: string; used_at: string | null }

/** A person's own two-step sign-in (GET /_patai/api/two-step). */
export type TwoStep = {
  authenticator: { since: string; set_up_again: boolean } | null
  /** Owners require it of them. */
  required: boolean
  set_up_needed: boolean
  /** Whether this page is at a name passkeys work at, and the names they do. */
  passkeys_here: boolean
  passkey_names: string[]
  passkeys: Passkey[]
  recovery_codes_left?: number
}

/** Whom owners require an authenticator of. */
export type Required = "off" | "owners" | "everyone"

export type Me = {
  person: Person
  must_change_password: boolean
  device: string
  session: number
  apps: AppRef[]
}

export type Code = { url: string; expires_at: string }

export type Job = {
  id: number
  kind: string
  target: string
  actor: string
  /** A person's name from People, for a job a person asked for. */
  actor_name?: string
  state: "queued" | "running" | "succeeded" | "failed"
  result: string
  boot_id: string
  created_at: string
  updated_at: string
}

export type Token = {
  id: number
  name: string
  scope: string
  created_by: string
  created_at: string
  expires_at: string | null
}

export type DiskStatus = {
  state: "ready" | "undecided" | "foreign" | "absent" | "unmounted"
  size: number
  /** Of a disk waiting for an answer only. How full the one in use is comes in the report (report.ts, dataDisk). */
  used: number
}

export type SshKey = {
  id: string
  type: string
  fingerprint: string
  comment: string
}

export type UpdateSlot = {
  name: string
  state: string
  version: string
  booted: boolean
  primary: boolean
}

export type UpdateCheck = {
  time: string
  ok: boolean
  detail: string
  offered?: string
  last_success?: string
  /** From a file the fleet signed; missing when the check found none. */
  channel?: string
  /** Unix seconds when the channel's file was signed. */
  sequence?: number
}

export type UpdateInstall = {
  time: string
  version: string
  source: string
  state: string
  detail: string
}

export type UploadedBundle = {
  version: string
  size: number
}

export type Updates = {
  channel: string
  channel_name: string
  auto_install: boolean
  auto_restart: boolean
  slots: UpdateSlot[]
  check: UpdateCheck | null
  tried: string
  busy: boolean
  installing: boolean
  percent: number
  step: string
  history: UpdateInstall[]
  upload: UploadedBundle | null
}

export type WorkloadPart = {
  name: string
  size: number
  here: boolean
  unchecked?: boolean
  partial?: number
}

/** A service of an app, as it runs now. Memory is its own; GPU memory is nvmap's count for its processes. */
export type WorkloadService = {
  name: string
  title: string
  image: string
  state: string
  healthy: boolean | null
  started_at?: string
  restarts: number
  memory: number | null
  gpu_memory: number | null
}

export type WorkloadStack = {
  name: string
  title: string
  version: string
  services: WorkloadService[]
  image: WorkloadPart
  models: WorkloadModel[]
  /** It runs one model at a time, chosen with Use. Without, it sees every model it has. */
  one_model: boolean
  /** What an owner's own model can be: gguf, safetensors. */
  formats: string[]
  /** What an owner can change, and their values for the model it runs. */
  settings: WorkloadSetting[]
  values?: WorkloadSettings
  /** An owner's secrets for it, such as a provider's key: only whether each is set. */
  /** Once: passed until the service has answered, such as the password of an account it makes at its first start. */
  secrets: { name: string; title: string; set: boolean; once?: boolean; used?: boolean }[]
  /** What it last said of its data, such as a migration that failed, and its Postgres clusters (docs/updates.md, Data
   * across slots). */
  data?: { record?: DataRecord; clusters?: { here: { Major: number; Gen: number }[] | null } }
}

/** A service's format.json: the version its data is at, and how its last start went. */
export type DataRecord = {
  version: number
  floor: number
  state: "ready" | "migrating" | "failed"
  error?: string
  detail?: string
  release?: string
}

/** A setting's value. Null is the model's own, which the service isn't told. */
export type SettingValue = number | string | boolean | null

export type WorkloadSetting = {
  name: string
  title: string
  about?: string
  type: "int" | "number" | "choice" | "bool"
  min?: number
  max?: number
  choices?: (number | string)[]
  /** What a choice is called, where its value won't do. */
  labels?: Record<string, string>
  unit?: string
  default: SettingValue
  /** "gateway" for one the console uses, which needs no restart. */
  for?: string
}

export type WorkloadSettings = {
  model: string
  values: Record<string, SettingValue>
  defaults: Record<string, SettingValue>
  changed: string[]
  limits: Record<string, number>
}

export type WorkloadModel = WorkloadPart & {
  title?: string
  kept?: boolean
  in_use?: boolean
  own?: boolean
  source?: string
  /** A pinned model's licence, and the rules its maker sets beyond it. */
  licence?: string
  conditions?: string
  /** Its notice files, its LICENSE first: GET .../models/{model}/notices/{n} reads the nth. */
  notices?: string[]
}

export type WorkloadFetch = {
  stack: string
  step: "image" | "model" | "checking" | "loading" | "ready" | "failed" | "stopped"
  total: number
  done: number
  source: string
  detail: string
  /** An owner's model, if that's what it's getting. */
  adding?: string
  time: string
}

export type AppAPI = {
  name: string
  title: string
  about: string
  /** The service behind it. */
  service: string
  always?: boolean
  default?: boolean
  /** Run for each person who uses it, rather than with the app. */
  person?: boolean
  routes: string[]
}

/** An app: what an owner turns on, made of services (docs/apps.md). */
export type App = {
  name: string
  title: string
  about: string
  /** Its own, such as Chat's release, or the node's release for one of the node's own, such as the AI API. */
  version: string
  apis: AppAPI[]
  services: string[] | null
  /** Set for an app that reaches its APIs with a key of its own, which owners' keys can't use. */
  key?: string
  /** Its own web pages, on a port of their own at the node's name. People sign in at the node's page. */
  ui?: { port: number; service: string }
  on: boolean
  apis_on: string[]
  /** The services it runs with its APIs as they are. */
  running: string[]
  /** Services it names that this release doesn't have. */
  missing?: string[]
}

export type WorkloadStatus = {
  /** The apps that are on. */
  chosen: string[]
  /** The services they need. */
  running: string[]
  apps: App[]
  disk: string
  busy: boolean
  fetch: WorkloadFetch | null
  /** Every service this release has. */
  stacks: WorkloadStack[]
  /** What the apps that are on need, by service, against the budget for apps, in MiB. `reserved` is the room kept for
   * a computer while its API is on, by its service: it's in `services`, and the budget grows by it. */
  memory: {
    budget: number
    services: Record<string, number>
    reserved?: Record<string, number>
    /** The same for the graphics card's own memory, on a node whose card has some. */
    graphics?: { budget: number; services: Record<string, number> }
  } | null
  /** Each service run for each person: the people whose runs. */
  people?: Record<string, string[]> | null
  /** Each service's night model, by service. */
  night?: Record<string, NightModel>
  asks?: Record<string, ModelAsk>
}

/** An app's ask for one of a service's models until `until`, such as Chat's for patbot, with what `for` in its words.
 * `state` is `switching` until it runs, `on` while it does, and `over` once it's past or ended early, with `why`. */
export type ModelAsk = {
  model: string
  app: string
  app_title: string
  for?: string
  since: string
  until: string
  state: "switching" | "on" | "over"
  why?: string
}

/** A service's night model: another of its models, run from `from` to `to` each night in `zone`. `state` is `day`
 * outside the night, `switching` while the model changes for it, `on` while it runs, and `skipped` for a night it
 * doesn't, with `why`. `start` and `end` are tonight's, or the next night's. */
export type NightModel = {
  model: string
  from: string
  to: string
  zone: string
  state: "day" | "switching" | "on" | "skipped"
  start: string
  end: string
  why?: string
}

/** An API key's limits. Zero is none, and no APIs is all of them. */
export type KeyLimits = {
  apis: string[]
  max_concurrent: number
  max_body: number
  tokens_per_day: number
  images_per_day: number
}

/** Whose AI use a row is: a person, a key, the app's own work, or people who were removed. */
export type UsageWho = {
  kind: "person" | "key" | "app" | "removed"
  id?: string
  name: string
  made_by?: string
  deleted?: boolean
  /** What a query's who= takes for it. */
  ref: string
}

/** A group's AI use (GET /api/v1/usage): only the fields it was grouped by are there. */
export type UsageRow = {
  day?: string
  /** YYYY-MM */
  month?: string
  app?: string
  app_title?: string
  who?: UsageWho
  part?: string
  model?: string
  where?: string
  requests: number
  errors: number
  input_tokens: number
  cached_tokens: number
  output_tokens: number
  images: number
  model_ms: number
  cost_usd: number
  cost_unknown: number
  /** An outside service's and its model's names as the owner set them, and its price, US$ a million tokens. */
  where_name?: string
  model_name?: string
  price_in?: number
  price_out?: number
}

export type UsageAnswer = {
  zone: string
  from: string
  to: string
  rows: UsageRow[]
  total: UsageRow
  /** Whether an owner has added an outside service. */
  outside: boolean
}

export type APIKey = Token & { limits: KeyLimits; today: UsageRow | null }

export type APIRequest = {
  id: number
  at: string
  day: string
  app: string
  key_id: number
  key: string
  person?: string
  part: string
  where: string
  api: string
  endpoint: string
  model: string
  status: number
  input_tokens: number
  cached_tokens: number
  output_tokens: number
  images: number
  millis: number
  model_ms: number
  cost_micros: number
  cost: "none" | "exact" | "estimate" | "unknown"
}

export type LogEntry = {
  cursor?: string
  time_us: number
  priority: number
  unit?: string
  ident?: string
  pid?: string
  stream?: "stdout" | "stderr"
  message: string
}

export type LogPage = {
  entries: LogEntry[]
  cursor: string
  more: boolean
  /** Why there's nothing to read: no data disk in use, or the workload has no container. */
  absent?: "disk" | "container"
  /** Following couldn't reach back to where it was, so lines were missed. */
  gap?: boolean
}

export type LogBoot = {
  id: string
  /** 0 is this start, -1 the one before. */
  index: number
  first?: string
  last?: string
}

export type LogIndex = {
  sources: { id: string; bundle: boolean }[]
  boots: LogBoot[]
}

export type AuditEntry = {
  seq: number
  boot_id: string
  at: string
  kind: "node" | "account"
  actor: string
  actor_name?: string
  origin: string
  source: string
  way: string
  action: string
  target: string
  person: string
  person_name?: string
  device: string
  session: string
  app: string
  result: string
  /** A refusal repeated from one address within a minute is one entry. */
  count: number
}

export type NetworkSetting = {
  mode: "dhcp" | "static"
  address?: string
  gateway?: string
  dns: string[]
}

export type NetworkPort = {
  id: string
  label: string
  connector: string
  interface: string | null
  carrier: boolean
  speed_mbps: number | null
  mac: string
  addresses: string[]
  link_local: string
  ipv6: string[]
  gateway: string
  dns: string[]
  saved: NetworkSetting
}

export type NetworkTrial = {
  id: string
  port: string
  setting: NetworkSetting
  applied: boolean
  /** Going back, and no longer to be kept. */
  reverting: boolean
  left_s: number
  urls: string[]
}

export type NetworkLast = {
  id: string
  port: string
  setting: NetworkSetting
  outcome: "kept" | "undone" | "went back"
  time: string
}

export type NetworkStatus = {
  ports: NetworkPort[]
  trial: NetworkTrial | null
  last: NetworkLast | null
  problem: string
  trial_s: number
  /** The unit's address this request came in on. */
  via: string
}

/** GET /api/v1/clock, from patai-clock. */
export type ClockStatus = {
  now_ms: number
  synced: boolean
  ntp: boolean
  server: string | null
  /** The backup RTC had lost the time when the unit started: it has no battery, or a flat one. */
  rtc_lost: boolean
  /** The last time an owner set it, this boot. */
  set: { from_ms: number; to_ms: number; ago_s: number } | null
  earliest_ms: number
  latest_ms: number
  /** Only after a setting: whether the battery RTC and timesyncd's saved time took it. */
  rtc_written?: boolean
  floor_saved?: boolean
}

/** One nvpmodel mode. A null limit is no limit. */
export type PowerModeInfo = { id: number; name: string; cores: number; cpu_mhz: number | null; gpu_mhz: number | null }

/** GET /api/v1/power-mode, from patai-power-mode. */
export type PowerStatus = {
  modes: PowerModeInfo[]
  default: number | null
  current: number | null
  saved: number | null
}

/** An owner's certificate, as the unit checked it. The key never leaves the unit. */
export type OwnerCertificate = {
  /** Where it's served. */
  names: string[]
  /** In it, but the unit's own certificate answers there. */
  unused: string[]
  subject: string
  issuer: string
  not_before: string
  not_after: string
  fingerprint: string
  chain: number
  /** The unit's clock may be wrong, so its dates weren't checked. */
  dates_unsure: boolean
}

/** GET /api/v1/certificate. */
export type CertificateStatus = {
  unit_fingerprint: string
  owner: OwnerCertificate | null
  /** Why a kept certificate isn't in use. */
  problem: string
  /** False in recovery mode, which has nowhere to keep one. */
  available: boolean
}

/** GET /api/v1/resources: how busy the unit is now. Bytes, and percent of all cores or of the GPU. */
export type Resources = {
  cpu_percent: number | null
  gpu_percent: number | null
  memory_total: number
  memory_used: number
  gpu_memory: number | null
  /** The graphics card's own memory, or absent where it shares the node's. */
  gpu_memory_total?: number
  swap_total: number
  swap_used: number
}

/** Remote access with Tailscale: tailscaled's state ("off", "starting", "NeedsLogin", "NeedsMachineAuth", "Running"…),
 *  the login URL while it waits for one, and the unit as its tailnet knows it. Owners only. */
export type TailscaleStatus = {
  available: boolean
  on: boolean
  state: string
  login_url?: string
  tailnet?: string
  name?: string
  addresses: string[]
  key_expiry?: string
  expired?: boolean
  health: string[]
  /** MagicDNS is on for the tailnet. */
  magic_dns: boolean
  /** The tailnet gives this unit's name a certificate: MagicDNS and HTTPS are on for it. */
  https: boolean
  /** `on` is the owner wanting it, which is the default: it's used as soon as the tailnet gives one. */
  certificate: { on: boolean; in_use: boolean; not_after?: string; problem?: string }
  logs: boolean
  version?: string
}

/** A DNS provider the unit can write a challenge record with, and what the owner gives for it. */
export type DomainProvider = {
  id: string
  title: string
  fields: { name: string; label: string; hint?: string; secret?: boolean; optional?: boolean; multiline?: boolean }[]
  narrow?: string
}

/** Remote access, Your own domain (docs/console.md). */
export type DomainStatus = {
  available: boolean
  providers: DomainProvider[]
  name?: string
  provider?: string
  /** off, getting (no certificate yet), in_use. */
  state: "off" | "getting" | "in_use"
  not_after?: string
  renew_at?: string
  problem?: string
  failing_since?: string
  waiting?: string
  /** Failing for a week, or a week left: the Status page says so. */
  warn: boolean
  /** The unit's addresses, to point the name at. */
  addresses: string[]
  resolves: string[]
  points_here: boolean
  /** Which of the provider's fields are kept, never their values. */
  credentials: { name: string; set: boolean }[]
}
