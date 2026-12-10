<!-- Turn on and off, and what's in the way: a download or a failure. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { accountFor, fetching, serviceTitle, stacksOf } from "#lib/apps.ts"
	import { capitalise } from "#lib/format.ts"
	import type { JobRun } from "#lib/state/work.svelte.ts"
	import type { App, WorkloadStatus } from "#lib/types.ts"
	import Downloading from "./Downloading.svelte"
	import JobResult from "./JobResult.svelte"
	import OwnerAccount from "./OwnerAccount.svelte"

	let { app, info, run }: { app: App; info: WorkloadStatus; run: JobRun } = $props()

	const stacks = $derived(stacksOf(app, info))
	const fetch = $derived(info.fetch && app.running.includes(info.fetch.stack) ? info.fetch : null)
	const downloading = $derived(fetching(info.fetch, app.running))
	const missing = $derived(
		stacks.some((stack) => !stack.image.here || stack.models.some((model) => model.kept && !model.here)),
	)
	const ready = $derived(info.disk === "ready")
	const base = $derived(`/api/v1/apps/${encodeURIComponent(app.name)}`)
	const account = $derived(accountFor(app, info))
	const job = $derived(run.job)
</script>

{#if downloading}<Downloading fetch={downloading} />{/if}
{#if fetch?.step === "failed" && !fetch.adding}
	<Notice level="warn" title="{serviceTitle(app, fetch.stack, info.stacks)} couldn't get ready">
		<p>{capitalise(fetch.detail)}.</p>
		{#if app.on}<p class="mt-1">The node tries again every 5 minutes.</p>{/if}
	</Notice>
{/if}
{#if fetch?.step === "stopped"}<Muted>The download stopped. It carries on from there next time.</Muted>{/if}
{#if app.on}
	{#each stacks.filter((stack) => stack.data?.record?.state === "failed") as stack (stack.name)}
		<Notice level="warn" title="{serviceTitle(app, stack.name, info.stacks)} couldn't start">
			<p>{stack.data?.record?.error}</p>
			{#if stack.data?.record?.detail}<p class="mt-1 text-muted-foreground">{stack.data.record.detail}</p>{/if}
		</Notice>
	{/each}
{/if}
<div class="grid gap-1.5">
	{#if app.on}
		<Button variant="outline" disabled={run.busy} onclick={() => run.start(`${base}/stop`)}>Turn off</Button>
	{:else if account}
		<OwnerAccount {app} stack={account} disabled={run.busy || !ready} ondone={() => run.start(`${base}/start`)} />
	{:else}
		<Button disabled={run.busy || !ready} onclick={() => run.start(`${base}/start`)}>Turn on</Button>
	{/if}
	{#if !app.on && downloading}
		<Button variant="outline" disabled={run.busy} onclick={() => run.start(`${base}/fetch/cancel`)}>Stop downloading</Button>
	{/if}
	{#if !app.on && !downloading && missing}
		<Button variant="outline" disabled={run.busy || !ready} onclick={() => run.start(`${base}/fetch`)}>Download only</Button>
	{/if}
</div>
{#if job?.target === app.name && (job.kind.includes("fetch") ? job.state === "failed" : true)}<JobResult {job} />{/if}
