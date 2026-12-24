<!-- One of an app's services' models: each to use, download or remove, and adding one of your own. -->
<script lang="ts">
	import { page } from "$app/state"
	import AddModel from "#lib/components/apps/AddModel.svelte"
	import JobResult from "#lib/components/apps/JobResult.svelte"
	import Models from "#lib/components/apps/Models.svelte"
	import AskPanel from "#lib/components/apps/AskPanel.svelte"
	import NightPanel from "#lib/components/apps/NightPanel.svelte"
	import { appJobs } from "#lib/components/apps/run.ts"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import { box } from "#lib/components/list/box.ts"
	import { serviceTitle, STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const run = appJobs(status)
	const name = $derived(page.params.app ?? "")
	const info = $derived(status.data)
	const app = $derived(info?.apps.find((item) => item.name === name))
	const stack = $derived(info?.stacks.find((item) => item.name === page.params.service))
	const job = $derived(run.job)
</script>

{#if app && stack && info}
	<SubHead {name} app={app.title} title={serviceTitle(app, stack.name, info.stacks)} />
	<div class={cn(box, "grid gap-3 p-4")}>
		<Models {stack} {run} />
		{#if job?.kind.startsWith("model-") && job.target.startsWith(`${stack.name}/`) && job.state === "failed"}<JobResult {job} />{/if}
	</div>
	{#if stack.formats.length > 0}<div><AddModel {stack} onadded={() => status.refresh()} /></div>{/if}
	{#if stack.one_model && stack.models.length > 1}
		<p class="px-1 text-sm text-muted-foreground">One runs at a time, for every app that uses it.</p>
		{@const ask = info.asks?.[stack.name]}
		{#if ask && ask.state !== "over"}<AskPanel {stack} {ask} />{/if}
		<NightPanel {stack} night={info.night?.[stack.name] ?? null} disabled={run.busy} onchange={() => status.refresh()} />
	{/if}
{/if}
