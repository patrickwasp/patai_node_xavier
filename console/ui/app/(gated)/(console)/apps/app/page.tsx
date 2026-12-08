"use client"

import { useEffect, useState } from "react"
import Link from "next/link"

import { AddModel, AppControls, APIs, appState, JobResult, Models, partState, Reach, serviceTitle, Services, stacksOf, useApps } from "@/components/apps"
import { ErrorNote, Muted, PageTitle, Panel, Row, Spinner, tones } from "@/components/common"
import { Keys } from "@/components/keys"
import { Secrets, Settings } from "@/components/settings"
import { Settled } from "@/components/settled"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@/components/ui/tabs"
import { RequestLog } from "@/components/usage"
import { bytes } from "@/lib/format"
import type { App, WorkloadStatus } from "@/lib/types"
import { cn } from "@/lib/utils"

/** The measured peaks are in MiB. */
const MIB = 1 << 20

/** What its services need, by their measured peaks, against the memory kept for apps, in the app's order. */
function MemoryRow({ app, info }: { app: App; info: WorkloadStatus }) {
  const memory = info.memory
  if (!memory) return null
  const stacks = stacksOf(app, info)
  const parts = Object.entries(memory.services).sort(
    ([a], [b]) => stacks.findIndex((stack) => stack.name === a) - stacks.findIndex((stack) => stack.name === b),
  )
  const total = parts.reduce((sum, [, mib]) => sum + mib, 0)
  const size = (mib: number) => bytes(mib * MIB)
  return (
    <Row label="Memory">
      {`${size(total)} of ${size(memory.budget)}: `}
      {parts.map(([service, mib]) => `${serviceTitle(app, service, info.stacks)} ${size(mib)}`).join(", ")}
    </Row>
  )
}

/** The tab in the address, so a reload or a link opens it again. */
function keepTab(tab: string) {
  const query = new URLSearchParams(window.location.search)
  if (tab === "overview") query.delete("tab")
  else query.set("tab", tab)
  window.history.replaceState(null, "", `?${query}`)
}

/** One app, in tabs: its state, how to reach it, its APIs and services; its models; its APIs' keys; their requests; and
 * its services' settings. It's /apps/app/?name=<app>&tab=<tab>. Its use is on Usage. */
export default function AppPage() {
  const apps = useApps()
  const { info, infoError, error, job, busy, start, reload } = apps
  // From the address once the page is in the browser: it's built ahead, for every app.
  const [name, setName] = useState<string | null>(null)
  const [tab, setTab] = useState("overview")
  useEffect(() => {
    const query = new URLSearchParams(window.location.search)
    setName(query.get("name") ?? "")
    setTab(query.get("tab") ?? "overview")
  }, [])
  const app = info?.apps.find((item) => item.name === name)
  const state = app && info ? appState(app, info) : null
  const stacks = app && info ? stacksOf(app, info) : []
  const withModels = stacks.filter((stack) => stack.models.length > 0 || stack.formats.length > 0)
  const withSettings = stacks.filter((stack) => stack.settings.length > 0 || stack.secrets.some((secret) => !secret.once))
  const tabs = app
    ? [
        { value: "overview", title: "Overview" },
        ...(withModels.length > 0 ? [{ value: "models", title: "Models" }] : []),
        ...(app.apis.length > 0 && !app.key ? [{ value: "keys", title: "Keys" }] : []),
        ...(app.apis.length > 0 || app.key ? [{ value: "requests", title: "Requests" }] : []),
        ...(withSettings.length > 0 ? [{ value: "settings", title: "Settings" }] : []),
      ]
    : []
  const current = tabs.some((item) => item.value === tab) ? tab : "overview"

  return (
    <>
      <PageTitle>{app?.title ?? ""}</PageTitle>
      <ErrorNote>{infoError}</ErrorNote>
      <ErrorNote>{error}</ErrorNote>
      {(info === null || name === null) && !infoError && (
        <div role="status" className="flex justify-center py-12">
          <Spinner />
          <span className="sr-only">Loading</span>
        </div>
      )}
      {info && name !== null && !app && <Muted>This node has no app called {name || "that"}.</Muted>}
      {app && state && info && (
        <Tabs
          value={current}
          onValueChange={(value) => {
            setTab(String(value))
            keepTab(String(value))
          }}
        >
          <TabsList>
            {tabs.map((item) => (
              <TabsTab key={item.value} value={item.value}>
                {item.title}
              </TabsTab>
            ))}
          </TabsList>
          <TabsPanel value="overview" className="grid items-start gap-4 md:grid-cols-2">
            <Panel title="State" action={<span className={cn("text-sm", tones[state.level].text)}>{state.text}</span>}>
              <Muted>{app.about}</Muted>
              <dl className="grid gap-1">
                <Row label="Version">{app.version}</Row>
                {stacks.map((stack) => (
                  <Row key={stack.name} label={`${serviceTitle(app, stack.name, info.stacks)} software`}>
                    {partState(stack.image)}
                  </Row>
                ))}
                {app.on && <MemoryRow app={app} info={info} />}
              </dl>
              <AppControls app={app} apps={apps} />
            </Panel>
            {app.on && (
              <Panel title="How to reach it">
                <Reach app={app} />
              </Panel>
            )}
            {app.apis.length > 0 && (
              <Panel title={app.key ? "What it uses" : "APIs"}>
                <APIs app={app} apps={apps} />
              </Panel>
            )}
            <Panel title="Services">
              <Services app={app} info={info} />
            </Panel>
          </TabsPanel>
          <TabsPanel value="models" className="grid items-start gap-4 md:grid-cols-2">
            <Settled at="models">
              {withModels.map((stack) => (
                <Panel
                  key={stack.name}
                  title={serviceTitle(app, stack.name, info.stacks)}
                  action={stack.formats.length > 0 && <AddModel stack={stack} onAdded={reload} />}
                >
                  <Models stack={stack} busy={busy} start={start} />
                  {job?.kind.startsWith("model-") && job.target.startsWith(`${stack.name}/`) && job.state === "failed" && (
                    <JobResult job={job} />
                  )}
                </Panel>
              ))}
            </Settled>
          </TabsPanel>
          {/* A tab whose parts ask the node for more shows once they have it (one paint). */}
          <TabsPanel value="keys">
            <Settled at="keys">
              <Panel title="Keys">
                <Keys app={app} />
              </Panel>
            </Settled>
          </TabsPanel>
          <TabsPanel value="requests" className="grid gap-4">
            <Settled at="requests">
              <Panel title="Requests">
                <RequestLog app={app} />
              </Panel>
              <Muted>
                Its use by day, person and model is on{" "}
                <Link
                  href={`/usage/view/?app=${encodeURIComponent(app.name)}`}
                  prefetch={false}
                  className="underline underline-offset-4"
                >
                  Usage
                </Link>
                .
              </Muted>
            </Settled>
          </TabsPanel>
          <TabsPanel value="settings" className="grid items-start gap-4 md:grid-cols-2">
            <Settled at="settings">
              {withSettings.map((stack) => (
                <Panel key={stack.name} title={serviceTitle(app, stack.name, info.stacks)}>
                  {stack.settings.length > 0 && <Settings stack={stack} onSaved={reload} />}
                  <Secrets stack={stack} onSaved={reload} />
                </Panel>
              ))}
            </Settled>
          </TabsPanel>
        </Tabs>
      )}
    </>
  )
}
