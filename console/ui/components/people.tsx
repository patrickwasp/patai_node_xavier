"use client"

import { useEffect, useMemo, useState } from "react"
import QRCode from "qrcode"
import { ExternalLink, KeyRound, LogOut, MonitorSmartphone, Plus, QrCode, ShieldCheck, Trash2, UserRound, Boxes } from "lucide-react"

import { Choice } from "@/components/choice"
import { CopyButton, ErrorNote, Field, Muted, Panel, Spinner } from "@/components/common"
import { ActionsHeader, columnsOf, DataTable, RowActions } from "@/components/data-table"
import { CurrentPassword, FormDialog } from "@/components/form-dialog"
import { useSession } from "@/components/session"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { DropdownMenuItem } from "@/components/ui/dropdown-menu"
import { Label } from "@/components/ui/label"
import { api, FormError, plainError } from "@/lib/api"
import { when } from "@/lib/format"
import { field, useLoad } from "@/lib/hooks"
import { auditAction, roleLabel, ROLES, wayLabel } from "@/lib/labels"
import type { AppRef, AuditEntry, Code, Device, Me, Person } from "@/lib/types"

// People on the node (patai_docs notes/people.md): each person's own Account, and an owner's People page. Words are
// short; how it works is in the docs.

/** Where an app's pages are, at the name this page was reached by. */
function appURL(app: AppRef): string {
  const port = app.port === "443" ? "" : `:${app.port}`
  return `https://${window.location.hostname.includes(":") ? `[${window.location.hostname}]` : window.location.hostname}${port}/`
}

/** A member's front page: their apps. */
export function MyApps() {
  const me = useLoad<Me>("/_patai/api/me")
  if (me.error) return <ErrorNote>{me.error}</ErrorNote>
  if (!me.data) return <Loading />
  const mine = me.data.apps.filter((app) => app.port && (me.data!.person.role === "owner" || me.data!.person.apps.includes(app.name)))
  return (
    <Panel title="Your apps">
      {mine.length === 0 ? (
        <Muted>None yet. Ask an owner.</Muted>
      ) : (
        <ul className="grid gap-2 sm:grid-cols-2">
          {mine.map((app) => (
            <li key={app.name}>
              <a
                href={appURL(app)}
                className="flex items-center justify-between rounded-lg border p-4 font-medium hover:bg-muted"
              >
                {app.title}
                <ExternalLink aria-hidden className="size-4 text-muted-foreground" />
              </a>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}

function Loading() {
  return (
    <div role="status" className="flex justify-center py-12">
      <Spinner />
      <span className="sr-only">Loading</span>
    </div>
  )
}

/** A patai://connect link as a QR, with when it runs out. */
function CodeQR({ code, label }: { code: Code; label: string }) {
  const [qr, setQr] = useState<string | null>(null)
  const [left, setLeft] = useState(0)
  useEffect(() => {
    let current = true
    QRCode.toDataURL(code.url, { margin: 1, width: 224 })
      .then((data) => current && setQr(data))
      .catch(() => current && setQr(null))
    return () => {
      current = false
    }
  }, [code.url])
  useEffect(() => {
    const tick = () => setLeft(Math.max(0, Math.round((new Date(code.expires_at).getTime() - Date.now()) / 1000)))
    tick()
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [code.expires_at])
  if (left === 0) return <Muted>Expired.</Muted>
  return (
    <div className="grid justify-items-center gap-2">
      {qr ? <img src={qr} alt={label} width={224} height={224} className="rounded-md border bg-white" /> : <Spinner />}
      <Muted>
        Scan with patai. {Math.floor(left / 60)}:{String(left % 60).padStart(2, "0")} left.
      </Muted>
    </div>
  )
}

const devices = columnsOf<Device>()

function deviceColumns(onSignOut: (device: Device) => void, current?: number) {
  return devices.columns([
    devices.accessor("device", {
      header: "Device",
      meta: { className: "font-medium" },
      cell: (cell) => (
        <>
          {cell.getValue() || (cell.row.original.kind === "phone" ? "Phone" : "Browser")}
          {cell.row.original.id === current && <span className="font-normal text-muted-foreground"> (this one)</span>}
        </>
      ),
    }),
    devices.accessor((d) => d.apps.join(", "), { id: "apps", header: "Apps" }),
    devices.accessor((d) => `${d.address} · ${wayLabel(d.way)}`, {
      id: "address",
      header: "From",
      meta: { className: "font-mono text-xs" },
    }),
    devices.accessor("used_at", { header: "Last used", enableGlobalFilter: false, cell: (cell) => when(cell.getValue()) }),
    devices.accessor("created_at", { header: "Signed in", enableGlobalFilter: false, cell: (cell) => when(cell.getValue()) }),
    devices.display({
      id: "actions",
      header: ActionsHeader,
      cell: ({ row: { original } }) => (
        <RowActions label={`Actions for ${original.device}`}>
          <DropdownMenuItem onClick={() => onSignOut(original)}>
            <LogOut aria-hidden />
            Sign out
          </DropdownMenuItem>
        </RowActions>
      ),
    }),
  ])
}

/** A person's own Account: name, password, devices, Connect phone. */
export function Account() {
  const session = useSession()
  const me = useLoad<Me>("/_patai/api/me")
  const list = useLoad<{ devices: Device[]; this: number }>("/_patai/api/devices")
  const [renaming, setRenaming] = useState(false)
  const [changing, setChanging] = useState(false)
  const [code, setCode] = useState<Code | null>(null)
  const [codeError, setCodeError] = useState<string | null>(null)
  const [everywhere, setEverywhere] = useState(false)
  const [codes, setCodes] = useState<string[] | null>(null)
  const [codesError, setCodesError] = useState<string | null>(null)

  const columns = useMemo(
    () =>
      deviceColumns(async (device) => {
        await api(`/_patai/api/devices/${device.id}`, { method: "DELETE" })
        if (device.id === list.data?.this) window.location.assign("/_patai/sign-in/?next=%2F")
        else await list.reload()
      }, list.data?.this),
    [list]
  )

  if (me.error) return <ErrorNote>{me.error}</ErrorNote>
  if (!me.data) return <Loading />
  const person = me.data.person

  return (
    <>
      <Panel title="You">
        <dl className="grid gap-2 text-sm sm:grid-cols-[10rem_1fr]">
          <dt className="text-muted-foreground">Name</dt>
          <dd>{person.name}</dd>
          <dt className="text-muted-foreground">Username</dt>
          <dd className="font-mono">{person.username}</dd>
          <dt className="text-muted-foreground">Role</dt>
          <dd>{roleLabel(person.role)}</dd>
        </dl>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="outline" onClick={() => setRenaming(true)}>
            <UserRound aria-hidden />
            Change name
          </Button>
          <Button size="sm" variant="outline" onClick={() => setChanging(true)}>
            <KeyRound aria-hidden />
            Change password
          </Button>
        </div>
      </Panel>

      {(me.data.recovery_codes_waiting || codes) && (
        <Panel
          title="Recovery codes"
          action={
            !codes && (
              <Button
                size="sm"
                variant="outline"
                onClick={async () => {
                  setCodesError(null)
                  try {
                    setCodes((await api<{ recovery_codes: string[] }>("/_patai/api/recovery-codes", { method: "POST" })).recovery_codes)
                  } catch (failure) {
                    setCodesError(plainError(failure))
                  }
                }}
              >
                <ShieldCheck aria-hidden />
                Show
              </Button>
            )
          }
        >
          <ErrorNote>{codesError}</ErrorNote>
          <Muted>Shown once. Each signs you in once if you forget your password.</Muted>
          {codes && (
            <>
              <ul className="grid grid-cols-2 gap-2 font-mono text-sm">
                {codes.map((code) => (
                  <li key={code}>{code}</li>
                ))}
              </ul>
              <div>
                <CopyButton text={codes.join("\n")} label="Copy" />
              </div>
            </>
          )}
        </Panel>
      )}

      <Panel
        title="Connect phone"
        action={
          <Button
            size="sm"
            variant="outline"
            onClick={async () => {
              setCodeError(null)
              try {
                setCode(await api<Code>("/_patai/api/connect", { method: "POST" }))
              } catch (failure) {
                setCodeError(plainError(failure))
              }
            }}
          >
            <QrCode aria-hidden />
            Show code
          </Button>
        }
      >
        <ErrorNote>{codeError}</ErrorNote>
        {code ? <CodeQR code={code} label="Connect phone code" /> : <Muted>Anyone who scans the code signs in as you.</Muted>}
      </Panel>

      <Panel
        title="Devices"
        action={
          <Button size="sm" variant="outline" onClick={() => setEverywhere(true)}>
            <LogOut aria-hidden />
            Sign out everywhere
          </Button>
        }
      >
        <Muted>Owners can see your devices, sign-ins and the addresses they came from.</Muted>
        <ErrorNote>{list.error}</ErrorNote>
        {list.data && (
          <DataTable
            id="my-devices"
            label="Devices"
            data={list.data.devices}
            columns={columns}
            rowId={(d) => String(d.id)}
            empty="None."
            hidden={["created_at"]}
            sort={[{ id: "used_at", desc: true }]}
          />
        )}
      </Panel>

      <Activity />

      <FormDialog
        open={renaming}
        onOpenChange={setRenaming}
        title="Change name"
        submit="Save"
        action={async (form) => {
          await api("/_patai/api/me", { method: "PUT", body: { name: field(form, "name") } })
          setRenaming(false)
          await me.reload()
          await session.reload()
        }}
      >
        <Field label="Name" name="name" defaultValue={person.name} maxLength={100} required />
      </FormDialog>

      <FormDialog
        open={changing}
        onOpenChange={setChanging}
        title="Change password"
        description="Your other devices are signed out."
        submit="Change"
        action={async (form) => {
          if (field(form, "password") !== field(form, "again")) throw new FormError("The two don't match.")
          await api("/_patai/api/password", {
            method: "POST",
            body: { current: field(form, "current"), password: field(form, "password") },
          })
          setChanging(false)
          await list.reload()
        }}
      >
        <Field label="Current password" name="current" type="password" autoComplete="current-password" required />
        <Field label="New password" name="password" type="password" autoComplete="new-password" hint="At least 10 characters." required />
        <Field label="New password again" name="again" type="password" autoComplete="new-password" required />
      </FormDialog>

      <FormDialog
        open={everywhere}
        onOpenChange={setEverywhere}
        title="Sign out everywhere?"
        description="Every device, this one too."
        submit="Sign out"
        destructive
        action={async () => {
          await api("/_patai/api/devices", { method: "DELETE" })
          window.location.assign("/_patai/sign-in/?next=%2F")
        }}
      />
    </>
  )
}

const entries = columnsOf<AuditEntry>()
const ACTIVITY = entries.columns([
  entries.accessor((e) => when(e.at) ?? "No date", {
    id: "at",
    header: "When",
    sortFn: (a, b) => a.original.seq - b.original.seq,
    meta: { className: "text-xs text-muted-foreground" },
  }),
  entries.accessor((e) => auditAction(e.action, e.result !== "ok"), { id: "action", header: "What", meta: { facet: {} } }),
  entries.accessor((e) => (e.actor_name && e.actor !== `person:${e.person}` ? e.actor_name : ""), { id: "by", header: "By" }),
  entries.accessor("device", { header: "Device" }),
  entries.accessor((e) => (e.way ? `${e.source} · ${wayLabel(e.way)}` : e.source), {
    id: "source",
    header: "From",
    meta: { className: "font-mono text-xs" },
  }),
  entries.accessor((e) => (e.result === "ok" ? "Ok" : e.result) + (e.count > 1 ? ` ×${e.count}` : ""), {
    id: "result",
    header: "Result",
    meta: { facet: {} },
  }),
])

/** What the trail holds about the person: what owners see of them. */
function Activity() {
  const list = useLoad<AuditEntry[]>("/_patai/api/activity")
  return (
    <Panel title="Activity">
      <Muted>Kept 90 days.</Muted>
      <ErrorNote>{list.error}</ErrorNote>
      {list.data && (
        <DataTable
          id="my-activity"
          label="Activity"
          data={list.data}
          columns={ACTIVITY}
          rowId={(e) => String(e.seq)}
          empty="Nothing yet."
          sort={[{ id: "at", desc: true }]}
          pageSize={10}
        />
      )}
    </Panel>
  )
}

const people = columnsOf<Person>()

type Shown = { title: string; password?: string; code?: Code }

/** The People page: an owner's. */
export function PeoplePanel() {
  const session = useSession()
  const list = useLoad<{ people: Person[]; apps: AppRef[] }>("/api/v1/people")
  const [adding, setAdding] = useState(false)
  const [setup, setSetup] = useState(false)
  const [shown, setShown] = useState<Shown | null>(null)
  const [appsOf, setAppsOf] = useState<Person | null>(null)
  const [roleOf, setRoleOf] = useState<Person | null>(null)
  const [resetting, setResetting] = useState<{ person: Person; setup: boolean } | null>(null)
  const [devicesOf, setDevicesOf] = useState<Person | null>(null)
  const [removing, setRemoving] = useState<Person | null>(null)
  const apps = list.data?.apps ?? []
  const title = (name: string) => apps.find((app) => app.name === name)?.title ?? name

  const columns = useMemo(
    () =>
      people.columns([
        people.accessor("name", {
          header: "Name",
          meta: { className: "font-medium" },
          cell: (cell) => (
            <>
              {cell.getValue()}
              {cell.row.original.id === session.id && <span className="font-normal text-muted-foreground"> (you)</span>}
            </>
          ),
        }),
        people.accessor("username", { header: "Username", meta: { className: "font-mono text-xs" } }),
        people.accessor((p) => roleLabel(p.role), { id: "role", header: "Role", meta: { facet: {} } }),
        people.accessor((p) => (p.role === "owner" ? "All" : p.apps.map(title).join(", ") || "None"), {
          id: "apps",
          header: "Apps",
        }),
        people.accessor((p) => (p.must_change_password ? "Not yet" : when(p.last_seen) ?? "Not yet"), {
          id: "last_seen",
          header: "Last here",
          enableGlobalFilter: false,
          sortFn: (a, b) => (a.original.last_seen ?? "").localeCompare(b.original.last_seen ?? ""),
        }),
        people.display({
          id: "actions",
          header: ActionsHeader,
          cell: ({ row: { original: p } }) => (
            <RowActions label={`Actions for ${p.name}`}>
              <DropdownMenuItem onClick={() => setDevicesOf(p)}>
                <MonitorSmartphone aria-hidden />
                Devices
              </DropdownMenuItem>
              {p.role !== "owner" && (
                <DropdownMenuItem onClick={() => setAppsOf(p)}>
                  <Boxes aria-hidden />
                  Apps
                </DropdownMenuItem>
              )}
              {p.id !== session.id && (
                <>
                  <DropdownMenuItem onClick={() => setRoleOf(p)}>
                    <ShieldCheck aria-hidden />
                    {p.role === "owner" ? "Make member" : "Make owner"}
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => setResetting({ person: p, setup: false })}>
                    <KeyRound aria-hidden />
                    Reset password
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => setResetting({ person: p, setup: true })}>
                    <QrCode aria-hidden />
                    Set-up code
                  </DropdownMenuItem>
                  <DropdownMenuItem variant="destructive" onClick={() => setRemoving(p)}>
                    <Trash2 aria-hidden />
                    Remove
                  </DropdownMenuItem>
                </>
              )}
            </RowActions>
          ),
        }),
      ]),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [session.id, apps]
  )

  const appBoxes = (chosen: string[]) => (
    <fieldset className="grid gap-1.5">
      <legend className="mb-1.5 text-sm font-medium">Apps</legend>
      {apps.map((app) => (
        <Label key={app.name} className="font-normal">
          <Checkbox name={`app-${app.name}`} defaultChecked={chosen.includes(app.name)} />
          {app.title}
        </Label>
      ))}
    </fieldset>
  )
  const chosenApps = (form: FormData) => apps.map((app) => app.name).filter((name) => form.get(`app-${name}`) === "on")

  return (
    <Panel
      title="People"
      action={
        <Button size="sm" variant="outline" onClick={() => setAdding(true)}>
          <Plus aria-hidden />
          Add
        </Button>
      }
    >
      <ErrorNote>{list.error}</ErrorNote>
      {list.data && (
        <DataTable
          id="people"
          label="People"
          data={list.data.people}
          columns={columns}
          rowId={(p) => p.id}
          empty="Nobody yet."
          sort={[{ id: "name", desc: false }]}
        />
      )}

      <FormDialog
        open={adding}
        onOpenChange={setAdding}
        title="Add a person"
        submit="Add"
        action={async (form) => {
          const result = await api<{ person: Person; password?: string; setup?: Code }>("/api/v1/people", {
            method: "POST",
            body: {
              username: field(form, "username"),
              name: field(form, "name"),
              role: field(form, "role"),
              apps: chosenApps(form),
              setup: field(form, "how") === "code",
              current_password: field(form, "current_password"),
            },
          })
          setAdding(false)
          setShown({ title: result.person.name, password: result.password, code: result.setup })
          await list.reload()
        }}
      >
        <Field label="Name" name="name" maxLength={100} required />
        <Field
          label="Username"
          name="username"
          hint="Lower case letters, numbers and . _ -"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          pattern="[a-zA-Z0-9][a-zA-Z0-9._\-]{0,63}"
          required
        />
        <Choice name="role" label="Role" options={ROLES} defaultValue="member" />
        {appBoxes(apps.filter((app) => app.name === "chat").map((app) => app.name))}
        <Choice
          name="how"
          label="Sign-in"
          defaultValue={setup ? "code" : "password"}
          onChange={(value) => setSetup(value === "code")}
          options={[
            { value: "password", label: "Password", hint: "Made for them, shown once." },
            { value: "code", label: "Set-up code", hint: "Their phone scans it, then they choose a password." },
          ]}
        />
        <CurrentPassword />
      </FormDialog>

      {appsOf && (
        <FormDialog
          open
          onOpenChange={() => setAppsOf(null)}
          title={`${appsOf.name}'s apps`}
          description="Taken away, an app keeps their data, out of their reach."
          submit="Save"
          action={async (form) => {
            await api(`/api/v1/people/${appsOf.id}`, { method: "PATCH", body: { apps: chosenApps(form) } })
            setAppsOf(null)
            await list.reload()
          }}
        >
          {appBoxes(appsOf.apps)}
        </FormDialog>
      )}

      {roleOf && (
        <FormDialog
          open
          onOpenChange={() => setRoleOf(null)}
          title={roleOf.role === "owner" ? `Make ${roleOf.name} a member?` : `Make ${roleOf.name} an owner?`}
          description={roleOf.role === "owner" ? "They stop running the node." : "They run the node, manage people and have every app."}
          submit={roleOf.role === "owner" ? "Make member" : "Make owner"}
          action={async (form) => {
            await api(`/api/v1/people/${roleOf.id}`, {
              method: "PATCH",
              body: { role: roleOf.role === "owner" ? "member" : "owner", current_password: field(form, "current_password") },
            })
            setRoleOf(null)
            await list.reload()
          }}
        >
          <CurrentPassword />
        </FormDialog>
      )}

      {resetting && (
        <FormDialog
          open
          onOpenChange={() => setResetting(null)}
          title={resetting.setup ? `Set-up code for ${resetting.person.name}` : `Reset ${resetting.person.name}'s password`}
          description="Signs them out everywhere. They choose a new password."
          submit={resetting.setup ? "Show code" : "Reset"}
          action={async (form) => {
            const body = { current_password: field(form, "current_password") }
            const id = resetting.person.id
            if (resetting.setup) {
              const result = await api<{ setup: Code }>(`/api/v1/people/${id}/setup-code`, { method: "POST", body })
              setShown({ title: resetting.person.name, code: result.setup })
            } else {
              const result = await api<{ password: string }>(`/api/v1/people/${id}/password`, { method: "POST", body })
              setShown({ title: resetting.person.name, password: result.password })
            }
            setResetting(null)
            await list.reload()
          }}
        >
          <CurrentPassword />
        </FormDialog>
      )}

      {removing && (
        <FormDialog
          open
          onOpenChange={() => setRemoving(null)}
          title={`Remove ${removing.name}?`}
          description="Everything of theirs in every app is deleted."
          submit="Remove"
          destructive
          action={async (form) => {
            await api(`/api/v1/people/${removing.id}`, {
              method: "DELETE",
              body: { username: field(form, "username"), current_password: field(form, "current_password") },
            })
            setRemoving(null)
            await list.reload()
          }}
        >
          <Field
            label={`Type ${removing.username}`}
            name="username"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            required
          />
          <CurrentPassword />
        </FormDialog>
      )}

      {devicesOf && <PersonDevices person={devicesOf} onClose={() => setDevicesOf(null)} />}

      {shown && (
        <Dialog open onOpenChange={() => setShown(null)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{shown.title}</DialogTitle>
              <DialogDescription>{shown.code ? "Their phone scans it with patai." : "Shown once. They change it when they sign in."}</DialogDescription>
            </DialogHeader>
            {shown.password && (
              <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
                <code className="font-mono text-lg">{shown.password}</code>
                <CopyButton text={shown.password} />
              </div>
            )}
            {shown.code && <CodeQR code={shown.code} label="Set-up code" />}
            <DialogFooter>
              <Button onClick={() => setShown(null)}>Done</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </Panel>
  )
}

/** A person's devices, for an owner, who can sign them out. */
function PersonDevices({ person, onClose }: { person: Person; onClose: () => void }) {
  const list = useLoad<Device[]>(`/api/v1/people/${person.id}/devices`)
  const [error, setError] = useState<string | null>(null)
  const columns = useMemo(
    () =>
      deviceColumns(async (device) => {
        setError(null)
        try {
          await api(`/api/v1/people/${person.id}/devices/${device.id}`, { method: "DELETE" })
          await list.reload()
        } catch (failure) {
          setError(plainError(failure))
        }
      }),
    [person.id, list]
  )
  return (
    <Dialog open onOpenChange={onClose}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{person.name}&apos;s devices</DialogTitle>
        </DialogHeader>
        <ErrorNote>{error ?? list.error}</ErrorNote>
        {list.data ? (
          <DataTable
            id="person-devices"
            label="Devices"
            data={list.data}
            columns={columns}
            rowId={(d) => String(d.id)}
            empty="None."
            hidden={["created_at"]}
            sort={[{ id: "used_at", desc: true }]}
          />
        ) : (
          <Loading />
        )}
        <DialogFooter>
          {list.data && list.data.length > 0 && (
            <Button
              variant="outline"
              onClick={async () => {
                setError(null)
                try {
                  await api(`/api/v1/people/${person.id}/devices`, { method: "DELETE" })
                  await list.reload()
                } catch (failure) {
                  setError(plainError(failure))
                }
              }}
            >
              <LogOut aria-hidden />
              Sign out everywhere
            </Button>
          )}
          <Button onClick={onClose}>Done</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
