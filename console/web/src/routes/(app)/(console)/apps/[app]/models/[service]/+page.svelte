<!-- One of an app's services' models: each to use, download or remove, and adding one of your own. -->
<script lang="ts">
	import { page } from "$app/state"
	import AddModel from "#lib/components/apps/AddModel.svelte"
	import JobResult from "#lib/components/apps/JobResult.svelte"
	import Models from "#lib/components/apps/Models.svelte"
	import AskRow from "#lib/components/apps/AskRow.svelte"
	import NightRow from "#lib/components/apps/NightRow.svelte"
	import { appJobs } from "#lib/components/apps/run.ts"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import { serviceTitle, STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"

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
	{#snippet add()}<AddModel {stack} onadded={() => status.refresh()} />{/snippet}
	<Section
		title="Models"
		action={stack.formats.length > 0 ? add : undefined}
		note={stack.one_model && stack.models.length > 1 ? "One runs at a time, for every app that uses it." : undefined}
	>
		<Models {stack} {run} />
		{#if job?.kind.startsWith("model-") && job.target.startsWith(`${stack.name}/`) && job.state === "failed"}<JobResult {job} />{/if}
	</Section>
	{#if stack.one_model && stack.models.length > 1}
		{@const ask = info.asks?.[stack.name]}
		{#if ask && ask.state !== "over"}<AskRow {stack} {ask} />{/if}
		<NightRow {stack} night={info.night?.[stack.name] ?? null} disabled={run.busy} onchange={() => status.refresh()} />
	{/if}
{/if}
