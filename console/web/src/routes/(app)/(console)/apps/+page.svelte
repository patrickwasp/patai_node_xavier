<!-- Apps: each app with what it's doing, turning it on and off, where to reach it and its use today; then models from
     outside services. -->
<script lang="ts">
	import AppControls from "#lib/components/apps/AppControls.svelte"
	import OutsideModels from "#lib/components/apps/outside/OutsideModels.svelte"
	import Reach from "#lib/components/apps/Reach.svelte"
	import { appJobs } from "#lib/components/apps/run.ts"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import TodayLine from "#lib/components/usage/TodayLine.svelte"
	import { appState, STATUS, TODAY } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"
	import { tones } from "#lib/tones.ts"
	import type { UsageAnswer, WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const status = resource<WorkloadStatus>(STATUS)
	// Every app's use today, in one answer.
	const today = resource<UsageAnswer>(TODAY)
	const run = appJobs(status)
	const info = $derived(status.data)
</script>

<svelte:head><title>{tabTitle("Apps")}</title></svelte:head>

<PageTitle hint="An app starts the services it needs. Two apps can share one.">Apps</PageTitle>
<ErrorNote error={status.error} />
<ErrorNote error={run.error} />
{#if info && info.disk !== "ready"}
	<Notice level="warn" title="The data disk isn't ready">
		Apps can't download or run until it is.{" "}<a href="/system/#disk" class="underline underline-offset-4"
			>See the System page</a
		>.
	</Notice>
{/if}
{#if info?.apps.length === 0}<Muted>This node has no apps.</Muted>{/if}
<div class="grid items-start gap-4 md:grid-cols-2">
	{#if info}
		{#each info.apps as app (app.name)}
			{@const state = appState(app, info)}
			{@const details = `/apps/app/?name=${encodeURIComponent(app.name)}`}
			<Panel>
				{#snippet title()}<a href={details} class="hover:underline hover:underline-offset-4">{app.title}</a>{/snippet}
				{#snippet action()}<span class={cn("text-sm", tones[state.level].text)}>{state.text}</span>{/snippet}
				<div class="grid gap-1">
					<Muted>{app.about}</Muted>
					<p class="text-xs text-muted-foreground">Version {app.version}</p>
				</div>
				<AppControls {app} {info} {run} />
				{#if app.on}<Reach {app} />{/if}
				{#if app.on && (app.apis.length > 0 || app.key) && today.data}
					<TodayLine row={today.data.rows.find((row) => row.app === app.name)} />
				{/if}
				<div class="flex gap-4 text-sm text-muted-foreground">
					<a href={details} class="underline underline-offset-4">Details</a>
					{#if app.apis.length > 0 && !app.key}
						<a href="{details}&tab=keys" class="underline underline-offset-4">Keys</a>
					{/if}
					{#if app.apis.length > 0 || app.key}
						<a href="/usage/view/?app={encodeURIComponent(app.name)}" class="underline underline-offset-4">Usage</a>
					{/if}
				</div>
			</Panel>
		{/each}
	{/if}
</div>
{#if info}<OutsideModels apps={info.apps} />{/if}
