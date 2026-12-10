<!-- One app, in tabs: its state, how to reach it, its APIs and services; its models; its APIs' keys; their requests; and
     its services' settings. It's /apps/app/?name=<app>&tab=<tab>, the tab in the address so a reload or a link opens
     it again. Its use is on Usage. -->
<script lang="ts">
	import { goto } from "$app/navigation"
	import { page } from "$app/state"
	import { Tabs } from "bits-ui"
	import AddModel from "#lib/components/apps/AddModel.svelte"
	import APIs from "#lib/components/apps/APIs.svelte"
	import AppControls from "#lib/components/apps/AppControls.svelte"
	import JobResult from "#lib/components/apps/JobResult.svelte"
	import Keys from "#lib/components/apps/Keys.svelte"
	import MemoryRow from "#lib/components/apps/MemoryRow.svelte"
	import Models from "#lib/components/apps/Models.svelte"
	import Reach from "#lib/components/apps/Reach.svelte"
	import { appJobs } from "#lib/components/apps/run.ts"
	import Secrets from "#lib/components/apps/Secrets.svelte"
	import Services from "#lib/components/apps/Services.svelte"
	import Settings from "#lib/components/apps/Settings.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import RequestLog from "#lib/components/usage/RequestLog.svelte"
	import { appState, partState, serviceTitle, STATUS, stacksOf } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"
	import { tones } from "#lib/tones.ts"
	import type { WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const run = appJobs(status)
	const refresh = () => void status.refresh()

	const info = $derived(status.data)
	const name = $derived(page.url.searchParams.get("name") ?? "")
	const app = $derived(info?.apps.find((item) => item.name === name))
	const state = $derived(app && info ? appState(app, info) : null)
	const stacks = $derived(app && info ? stacksOf(app, info) : [])
	const withModels = $derived(stacks.filter((stack) => stack.models.length > 0 || stack.formats.length > 0))
	const withSettings = $derived(
		stacks.filter((stack) => stack.settings.length > 0 || stack.secrets.some((secret) => !secret.once)),
	)
	const tabs = $derived(
		app
			? [
					{ value: "overview", title: "Overview" },
					...(withModels.length > 0 ? [{ value: "models", title: "Models" }] : []),
					...(app.apis.length > 0 && !app.key ? [{ value: "keys", title: "Keys" }] : []),
					...(app.apis.length > 0 || app.key ? [{ value: "requests", title: "Requests" }] : []),
					...(withSettings.length > 0 ? [{ value: "settings", title: "Settings" }] : []),
				]
			: [],
	)
	const tab = $derived(page.url.searchParams.get("tab") ?? "overview")
	const current = $derived(tabs.some((item) => item.value === tab) ? tab : "overview")

	/** The tab in the address, so a reload or a link opens it again. */
	function choose(next: string) {
		const query = new URLSearchParams(page.url.search)
		if (next === "overview") query.delete("tab")
		else query.set("tab", next)
		void goto(`${page.url.pathname}?${query}`, { replace: true, reset: false })
	}
</script>

<svelte:head><title>{tabTitle("Apps")}</title></svelte:head>

<PageTitle>{app?.title ?? ""}</PageTitle>
<ErrorNote error={status.error} />
<ErrorNote error={run.error} />
{#if info && !app}<Muted>This node has no app called {name || "that"}.</Muted>{/if}
{#if app && state && info}
	<Tabs.Root bind:value={() => current, choose} class="grid gap-4">
		<Tabs.List class="-mx-1 flex gap-1 overflow-x-auto border-b px-1 pb-2 [scrollbar-width:none]">
			{#each tabs as item (item.value)}
				<Tabs.Trigger
					value={item.value}
					class="shrink-0 rounded-md px-3 py-2 text-sm whitespace-nowrap text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 data-active:bg-muted data-active:font-medium data-active:text-foreground"
				>
					{item.title}
				</Tabs.Trigger>
			{/each}
		</Tabs.List>
		<Tabs.Content value="overview" class="grid items-start gap-4 outline-none md:grid-cols-2">
			{#if current === "overview"}
				<Panel title="State">
					{#snippet action()}<span class={cn("text-sm", tones[state.level].text)}>{state.text}</span>{/snippet}
					<Muted>{app.about}</Muted>
					<dl class="grid gap-1">
						<Row label="Version">{app.version}</Row>
						{#each stacks as stack (stack.name)}
							<Row label="{serviceTitle(app, stack.name, info.stacks)} software">{partState(stack.image)}</Row>
						{/each}
						{#if app.on}<MemoryRow {app} {info} />{/if}
					</dl>
					<AppControls {app} {info} {run} />
				</Panel>
				{#if app.on}
					<Panel title="How to reach it"><Reach {app} /></Panel>
				{/if}
				{#if app.apis.length > 0}
					<Panel title={app.key ? "What it uses" : "APIs"}><APIs {app} {info} {run} /></Panel>
				{/if}
				<Panel title="Services"><Services {app} {info} /></Panel>
			{/if}
		</Tabs.Content>
		<Tabs.Content value="models" class="grid items-start gap-4 outline-none md:grid-cols-2">
			{#if current === "models"}
				{#each withModels as stack (stack.name)}
					{@const job = run.job}
					<Panel title={serviceTitle(app, stack.name, info.stacks)}>
						{#snippet action()}
							{#if stack.formats.length > 0}<AddModel {stack} onadded={() => status.refresh()} />{/if}
						{/snippet}
						<Models {stack} {run} />
						{#if job?.kind.startsWith("model-") && job.target.startsWith(`${stack.name}/`) && job.state === "failed"}
							<JobResult {job} />
						{/if}
					</Panel>
				{/each}
			{/if}
		</Tabs.Content>
		<Tabs.Content value="keys" class="outline-none">
			{#if current === "keys"}
				<Panel title="Keys"><Keys {app} /></Panel>
			{/if}
		</Tabs.Content>
		<Tabs.Content value="requests" class="grid gap-4 outline-none">
			{#if current === "requests"}
				<Panel title="Requests"><RequestLog {app} /></Panel>
				<Muted>
					Its use by day, person and model is on{" "}<a
						href="/usage/view/?app={encodeURIComponent(app.name)}"
						class="underline underline-offset-4">Usage</a
					>.
				</Muted>
			{/if}
		</Tabs.Content>
		<Tabs.Content value="settings" class="grid items-start gap-4 outline-none md:grid-cols-2">
			{#if current === "settings"}
				{#each withSettings as stack (stack.name)}
					<Panel title={serviceTitle(app, stack.name, info.stacks)}>
						{#if stack.settings.length > 0}<Settings {stack} onsaved={refresh} />{/if}
						<Secrets {stack} onsaved={refresh} />
					</Panel>
				{/each}
			{/if}
		</Tabs.Content>
	</Tabs.Root>
{/if}
