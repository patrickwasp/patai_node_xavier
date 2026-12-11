<!-- Apps: what needs the owner, then every app the node has in one list, each with its status and version, opening its
     own page (patai_docs design/node-ui/apps-plan.md, as Patrick changed it on 2026-12-11). patai's own apps only: there's
     no store, and an app that isn't downloaded is a row like the others. -->
<script lang="ts">
	import AppIcon from "#lib/components/apps/AppIcon.svelte"
	import { appJobs } from "#lib/components/apps/run.ts"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import StateText from "#lib/components/list/StateText.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Search from "@lucide/svelte/icons/search"
	import type { Outside } from "#lib/components/apps/outside/outside.ts"
	import { appPath, appStatus, jobWords, OUTSIDE, STATUS } from "#lib/apps.ts"
	import { jobFinished } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"
	import type { Me, WorkloadStatus } from "#lib/types.ts"

	/** More than this many apps, and the list has a field to find one. */
	const FIND_FROM = 9

	const status = resource<WorkloadStatus>(STATUS)
	const outside = resource<Outside>(OUTSIDE)
	const me = resource<Me>("/_patai/api/me")
	const run = appJobs(status)
	const info = $derived(status.data)
	let find = $state("")

	const icons = $derived(new Map((me.data?.apps ?? []).map((app) => [app.name, app.icon ?? null])))
	const apps = $derived(
		(info?.apps ?? [])
			.map((app) => ({ app, status: appStatus(app, info!) }))
			.sort((a, b) => a.app.title.localeCompare(b.app.title)),
	)
	const needs = $derived(apps.filter((item) => item.status.needs))
	const wanted = $derived(find.trim().toLowerCase())
	const shown = $derived(
		wanted ? apps.filter(({ app }) => `${app.title} ${app.about}`.toLowerCase().includes(wanted)) : apps,
	)
	/** What a job from this page is doing to an app, while it runs. */
	const busy = (name: string) =>
		run.job && !jobFinished(run.job) && run.job.target.split("/")[0] === name ? jobWords(run.job.kind) : null
	const services = $derived(outside.data?.providers.map((service) => service.title).join(", ") || "None")
</script>

<svelte:head><title>{tabTitle("Apps")}</title></svelte:head>

<PageTitle>Apps</PageTitle>
<ErrorNote error={status.error} />
{#if info && info.disk !== "ready"}
	<Notice level="warn" title="The data disk isn't ready">
		Apps can't download or run until it is.{" "}<a href="/system/#disk" class="underline underline-offset-4"
			>See the System page</a
		>.
	</Notice>
{/if}
{#if info}
	{#if needs.length > 0}
		<Section title="Needs you">
			<List>
				{#each needs as { app, status: state } (app.name)}
					<ListRow href={appPath(app.name)} name={app.title}>
						{#snippet icon()}<AppIcon src={icons.get(app.name)} title={app.title} />{/snippet}
						{#snippet sub()}<StateText level={state.level} text={state.needs ?? state.text} />{/snippet}
					</ListRow>
				{/each}
			</List>
		</Section>
	{/if}
	{#if apps.length === 0}
		<p class="text-sm text-muted-foreground">This node has no apps.</p>
	{:else}
		{#snippet all()}
			{#if apps.length >= FIND_FROM}
				<label
					class="flex h-10 items-center gap-2 rounded-lg border bg-card px-3 text-muted-foreground focus-within:ring-2 focus-within:ring-ring"
				>
					<Search aria-hidden="true" class="size-4 shrink-0" />
					<input
						type="search"
						bind:value={find}
						placeholder="Find an app"
						aria-label="Find an app"
						class="h-full w-full min-w-0 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
					/>
				</label>
			{/if}
			<List>
				{#each shown as { app, status: state } (app.name)}
					{@const doing = busy(app.name)}
					<ListRow href={appPath(app.name)} name={app.title} value={app.version}>
						{#snippet icon()}<AppIcon src={icons.get(app.name)} title={app.title} />{/snippet}
						{#snippet sub()}
							{#if doing}{doing}{:else}<StateText level={state.level} text={state.text} />{/if}
						{/snippet}
					</ListRow>
				{:else}
					<p class="px-4 py-7 text-center text-sm text-muted-foreground">No app called that.</p>
				{/each}
			</List>
		{/snippet}
		{#if needs.length > 0}
			<Section title="All apps">{@render all()}</Section>
		{:else}
			<div class="grid gap-2">{@render all()}</div>
		{/if}
	{/if}
	<Section title="More">
		<List>
			<ListRow href="/apps/outside/" name="Models from services" sub={services} />
		</List>
	</Section>
{/if}
