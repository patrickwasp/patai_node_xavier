<!-- An app's own page, /apps/<app>/, in the Usage page's language (patai_docs design/node-ui/apps-plan.md): its head with
     the one thing to do (Open, Turn on, or what's under way), what needs the owner, its figures, then rows that open
     pages of their own or switch where they stand, and Turn off alone at the foot, asking first. -->
<script lang="ts">
	import { page } from "$app/state"
	import AppIcon from "#lib/components/apps/AppIcon.svelte"
	import JobResult from "#lib/components/apps/JobResult.svelte"
	import OwnerAccount from "#lib/components/apps/OwnerAccount.svelte"
	import { appJobs } from "#lib/components/apps/run.ts"
	import BackLink from "#lib/components/BackLink.svelte"
	import CopyButton from "#lib/components/CopyButton.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Figures from "#lib/components/list/Figures.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button, buttonVariants } from "#lib/components/ui/button/index.ts"
	import Switch from "#lib/components/ui/Switch.svelte"
	import {
		accountFor,
		address,
		appPath,
		appStatus,
		downloadSize,
		jobWords,
		KEYS,
		keysOf,
		memorySplit,
		serviceTitle,
		sharedWith,
		shown,
		STATUS,
		stacksOf,
		servicesOf,
		TODAY,
	} from "#lib/apps.ts"
	import { bytes } from "#lib/format.ts"
	import { jobFinished } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"
	import type { APIKey, AppAPI, Me, Person, UsageAnswer, WorkloadStack, WorkloadStatus } from "#lib/types.ts"
	import { compact, tokensOf } from "#lib/usage.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const people = resource<{ people: Person[] }>("/api/v1/people")
	const keys = resource<APIKey[]>(KEYS)
	const today = resource<UsageAnswer>(TODAY)
	const me = resource<Me>("/_patai/api/me")
	const run = appJobs(status)

	const name = $derived(page.params.app ?? "")
	const info = $derived(status.data)
	const app = $derived(info?.apps.find((item) => item.name === name))
	const current = $derived(app && info ? appStatus(app, info) : null)
	const base = $derived(`/api/v1/apps/${encodeURIComponent(name)}`)
	const icon = $derived(me.data?.apps.find((item) => item.name === name)?.icon ?? null)
	const doing = $derived(run.job && !jobFinished(run.job) && run.job.target.split("/")[0] === name ? run.job : null)
	const failedJob = $derived(run.job && run.job.target.split("/")[0] === name && run.job.state === "failed" ? run.job : null)
	const account = $derived(app && info && !app.on ? accountFor(app, info) : null)
	const missing = $derived(app && info ? downloadSize(app, info) : 0)
	// Its address stays when it's off, so turning it off or on moves nothing on the page.
	const reach = $derived(app ? address(app) : null)
	const hasPeople = $derived(Boolean(app?.ui))
	const stacks = $derived(app && info ? (app.on ? stacksOf(app, info) : servicesOf(app).map((s) => info.stacks.find((x) => x.name === s)).filter((s) => s !== undefined)) : [])
	const withModels = $derived(stacks.filter((stack) => stack.models.length > 0 || stack.formats.length > 0))
	const withSettings = $derived(stacks.filter((stack) => stack.settings.length > 0 || stack.secrets.some((secret) => !secret.once)))
	const row = $derived(today.data?.rows.find((item) => item.app === name))

	// Who has it: owners have every app.
	const everyone = $derived(people.data?.people ?? [])
	const having = $derived(everyone.filter((person) => person.role === "owner" || person.apps.includes(name)))
	const reaching = $derived(app && keys.data ? keysOf(app, keys.data) : [])

	const figures = $derived.by((): [string, string, string?][] => {
		if (!app || !info) return []
		const out: [string, string, string?][] = []
		if (hasPeople) out.push(["People", String(having.length), `of ${everyone.length}`])
		else if (app.apis.length > 0 && !app.key) out.push(["Keys", String(reaching.length)])
		else out.push(["Services", String(stacks.length)])
		// The same cells on or off, so a change of state changes figures, not the page's shape.
		out.push(["Today", String(row?.requests ?? 0), row?.requests === 1 ? "request" : "requests"])
		const memory = memorySplit(app, info)
		if (!app.on && missing > 0) out.push(["Download", bytes(missing), "before it runs"])
		else if (!memory) out.push(["Memory", "None", "while it's off"])
		else {
			// The room kept for its computer is the app's own, named as the node's budget names it.
			const kept = memory.reserved.reduce((sum, [, size]) => sum + size, 0)
			const keptWords = memory.reserved.map(([service, size]) => `${serviceTitle(app, service, info.stacks)}, reserved ${bytes(size)}`)
			if (memory.own + kept === 0) out.push(["Memory", bytes(memory.shared), "All shared"])
			else {
				const detail = [memory.shared ? `+ ${bytes(memory.shared)} shared` : null, ...keptWords].filter(Boolean).join(" · ")
				out.push(["Memory", bytes(memory.own + kept), detail || undefined])
			}
		}
		out.push(["Version", app.version])
		return out
	})

	const apiOn = (api: AppAPI) => Boolean(api.always || app?.apis_on.includes(api.name))
	function apiLine(api: AppAPI): string {
		if (doing && run.job?.target === `${name}/${api.name}`) return jobWords(run.job.kind)
		const stack = info?.stacks.find((item) => item.name === api.service)
		const model = stack?.models.find((item) => item.in_use)
		const others = app && info ? sharedWith(app, api.service, info) : []
		return [api.always ? "Always on" : null, model ? model.title || model.name : null, others.length ? `shared with ${others.join(", ")}` : null]
			.filter(Boolean)
			.join(" · ")
	}
	function settingsLine(stack: WorkloadStack): string {
		const settings = stack.settings.slice(0, 2).map((setting) => shown(setting, stack.values?.values[setting.name] ?? null))
		const unset = stack.secrets.filter((secret) => !secret.once && !secret.set).length
		return [...settings, unset ? `${unset} ${unset === 1 ? "key" : "keys"} not set` : null].filter(Boolean).join(" · ")
	}
	const modelsLine = (stack: WorkloadStack) => {
		const inUse = stack.models.filter((model) => model.in_use)
		return inUse.length === 1 ? inUse[0].title || inUse[0].name : `${stack.models.filter((model) => model.here).length} on the node`
	}

	let asking = $state(false)
	const offWords = $derived(
		app?.ui
			? "Everyone using it is cut off until it's on again. Its data stays."
			: "Programs using its keys stop working until it's on again.",
	)
</script>

<svelte:head><title>{tabTitle(app?.title ?? "Apps")}</title></svelte:head>

<BackLink href="/apps/" class="-mb-3">Apps</BackLink>
<ErrorNote error={status.error} />
{#if info && !app}
	<h1 class="text-xl font-semibold">No such app</h1>
	<p class="text-sm text-muted-foreground">This node has no app called {name || "that"}.</p>
{/if}
{#if app && info && current}
	<div class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-1">
		<AppIcon src={icon} title={app.title} size="lg" />
		<div class="grid min-w-0 gap-0.5">
			<h1 class="text-xl font-semibold">{app.title}</h1>
			<p class="text-sm text-muted-foreground">{app.about}</p>
		</div>
		<!-- Always there and always 44 px, so turning the app off or on changes what's in it, not the page's shape. -->
		<div class="col-span-2 mt-3 flex min-h-11 flex-wrap items-center gap-2">
			{#if doing}
				<span role="status" class="flex items-center gap-2 text-sm text-muted-foreground"
					><Spinner class="size-4" />{jobWords(doing.kind)}</span
				>
			{:else if current.text.startsWith("Downloading") || current.text === "Getting ready"}
				<div class="grid min-w-0 flex-1 gap-1.5 sm:max-w-80">
					{#if current.progress !== undefined}<ProgressBar percent={Math.round(current.progress * 100)} label="How much has arrived" />{/if}
					<span class="text-sm text-muted-foreground">{current.text}</span>
				</div>
				{#if !app.on}
					<Button variant="outline" disabled={run.busy} onclick={() => run.start(`${base}/fetch/cancel`)}>Stop</Button>
				{/if}
			{:else if !app.on}
				{#if account}
					<OwnerAccount {app} stack={account} disabled={run.busy || info.disk !== "ready"} ondone={() => run.start(`${base}/start`)} />
				{:else}
					<Button class="min-w-32" disabled={run.busy || info.disk !== "ready"} onclick={() => run.start(`${base}/start`)}>Turn on</Button>
				{/if}
				{#if missing > 0}
					<Button variant="outline" disabled={run.busy || info.disk !== "ready"} onclick={() => run.start(`${base}/fetch`)}
						>Download only</Button
					>
				{/if}
			{:else if reach?.open}
				<a href={reach.url} target="_blank" rel="noopener" class={buttonVariants({ class: "min-w-32" })}>Open</a>
			{:else if reach}
				<!-- An app with no pages of its own, such as the AI API: its address is what to use it by. -->
				<code class="min-w-0 font-mono text-sm break-all">{reach.url}</code>
				<CopyButton text={reach.url} label="Copy the address" compact />
			{:else}
				<span class="text-sm text-muted-foreground">On</span>
			{/if}
		</div>
	</div>

	{#if current.needs && !doing}
		<Notice level={current.level} title={current.needs}>
			<Button
				size="sm"
				variant="outline"
				class="mt-1"
				disabled={run.busy}
				onclick={() => run.start(`${base}/${current.text === "Couldn't download" ? "fetch" : "start"}`)}>Try again</Button
			>
		</Notice>
	{/if}
	{#if failedJob}<JobResult job={failedJob} />{/if}

	<Figures cells={figures} />

	{#if hasPeople}
		<Section title="Who">
			<List>
				<ListRow
					href={appPath(name, "people/")}
					name="People"
					sub={having.length === everyone.filter((p) => p.role === "owner").length ? "Owners only" : having.map((p) => p.name).join(", ")}
				/>
			</List>
		</Section>
	{:else if app.apis.length > 0 && !app.key}
		<Section title="Who">
			<List>
				<ListRow href={appPath(name, "keys/")} name="Keys" sub={reaching.length ? reaching.map((key) => key.name).join(", ") : "No keys yet"} />
			</List>
		</Section>
	{/if}

	{#if reach?.open}
		<Section title="Address">
			<List>
				<ListRow name={reach.url} mono>
					{#snippet end()}<CopyButton text={reach.url} label="Copy the address" compact />{/snippet}
				</ListRow>
			</List>
		</Section>
	{/if}

	{#if app.apis.length > 0}
		<Section title="Features">
			<List>
				{#each app.apis as api (api.name)}
					{@const on = apiOn(api)}
					<ListRow name={api.title} sub={apiLine(api) || null}>
						{#snippet end()}
							{#if !api.always}
								<Switch
									checked={on}
									label={api.title}
									disabled={run.busy}
									onchange={(next) => run.start(`${base}/apis/${encodeURIComponent(api.name)}/${next ? "on" : "off"}`)}
								/>
							{/if}
						{/snippet}
					</ListRow>
				{/each}
			</List>
		</Section>
	{/if}

	{#if withModels.length > 0}
		<Section title="Models">
			<List>
				{#each withModels as stack (stack.name)}
					<ListRow
						href={appPath(name, `models/${encodeURIComponent(stack.name)}/`)}
						name={serviceTitle(app, stack.name, info.stacks)}
						sub={modelsLine(stack)}
						value={String(stack.models.length)}
					/>
				{/each}
			</List>
		</Section>
	{/if}

	{#if withSettings.length > 0}
		<Section title="Settings">
			<List>
				{#each withSettings as stack (stack.name)}
					<ListRow
						href={appPath(name, `settings/${encodeURIComponent(stack.name)}/`)}
						name={serviceTitle(app, stack.name, info.stacks)}
						sub={settingsLine(stack) || null}
					/>
				{/each}
			</List>
		</Section>
	{/if}

	{#if app.apis.length > 0 || app.key}
		<Section title="Activity">
			<List>
				<ListRow href="/usage/view/?app={encodeURIComponent(name)}" name="Usage" value={row ? `${compact(tokensOf(row))} tokens today` : null} />
				<ListRow href={appPath(name, "requests/")} name="Requests" />
			</List>
		</Section>
	{/if}

	<Section title="About">
		<List>
			<ListRow href={appPath(name, "services/")} name="Services" value={String(stacks.length)} />
		</List>
	</Section>

	{#if app.on && !doing}
		<button
			type="button"
			class="mt-2 min-h-13 w-full rounded-xl border bg-card px-4 font-medium outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
			disabled={run.busy}
			onclick={() => (asking = true)}>Turn off {app.title}</button
		>
	{/if}

	<AlertDialog.Root bind:open={asking}>
		<AlertDialog.Content>
			<AlertDialog.Header>
				<AlertDialog.Title>Turn off {app.title}?</AlertDialog.Title>
				<AlertDialog.Description>{offWords}</AlertDialog.Description>
			</AlertDialog.Header>
			<AlertDialog.Footer>
				<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
				<AlertDialog.Action
					onclick={() => {
						asking = false
						void run.start(`${base}/stop`)
					}}>Turn off</AlertDialog.Action
				>
			</AlertDialog.Footer>
		</AlertDialog.Content>
	</AlertDialog.Root>
{/if}
