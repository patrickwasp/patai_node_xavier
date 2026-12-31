<!-- A service's models, each to use, download or remove. Adding one is AddModel, beside it. Use asks first: the one model a
     service runs is every app's that uses it, and its answers pause while it loads. -->
<script lang="ts">
	import Confirm from "#lib/components/Confirm.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import RowActions from "#lib/components/table/RowActions.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { modelState } from "#lib/apps.ts"
	import { bytes } from "#lib/format.ts"
	import type { JobRun } from "#lib/state/work.svelte.ts"
	import type { WorkloadModel, WorkloadStack } from "#lib/types.ts"

	let { stack, run }: { stack: WorkloadStack; run: JobRun } = $props()

	let using = $state<WorkloadModel | null>(null)
	let asking = $state(false)
	let removing = $state<WorkloadModel | null>(null)
	let askingRemove = $state(false)

	const base = $derived(`/api/v1/workloads/${encodeURIComponent(stack.name)}/models`)
	const path = (model: WorkloadModel) => `${base}/${encodeURIComponent(model.name)}`
	const fetch = (model: WorkloadModel) => void run.start(`${path(model)}/fetch`)
	const words = (model: WorkloadModel) =>
		[model.own ? (model.source ? `Yours, from ${model.source}` : "Yours, uploaded") : null, modelState(model)]
			.filter(Boolean)
			.join(" · ")
</script>

{#if stack.models.length === 0}
	<Empty title="No models yet" />
{:else}
	<List>
		{#each stack.models as model (model.name)}
			{@const title = model.title || model.name}
			<!-- The one model a service runs goes only once another is chosen; one of many can go at any time. -->
			{@const fixed = model.in_use && stack.one_model}
			{@const missing = !model.here && !model.partial}
			{@const removable = model.here || model.kept || model.own}
			<ListRow name={title} sub={words(model)}>
				{#snippet end()}
					<span class="flex items-center gap-1">
						{#if fixed}
							<span class="text-sm font-medium">In use</span>
						{:else if stack.one_model}
							<Button size="sm" variant="outline" disabled={run.busy} onclick={() => ((using = model), (asking = true))}>
								Use
							</Button>
						{:else if missing}
							<Button size="sm" variant="outline" disabled={run.busy} onclick={() => fetch(model)}>Download</Button>
						{/if}
						{#if !fixed && (removable || (missing && stack.one_model))}
							<RowActions label="More for {title}">
								{#if missing && stack.one_model}
									<DropdownMenu.Item disabled={run.busy} onSelect={() => fetch(model)}>Download</DropdownMenu.Item>
								{/if}
								{#if removable}
									<DropdownMenu.Item
										variant="destructive"
										disabled={run.busy}
										onSelect={() => ((removing = model), (askingRemove = true))}>Remove</DropdownMenu.Item
									>
								{/if}
							</RowActions>
						{/if}
					</span>
				{/snippet}
			</ListRow>
		{/each}
	</List>
{/if}

<Confirm bind:open={asking} title="Use {using?.title || using?.name}?" action="Use" onconfirm={() => {
	if (using) void run.start(`${path(using)}/use`)
}}>
	For every app that uses {stack.title}.{using && !using.here ? ` It downloads ${bytes(using.size - (using.partial ?? 0))} first.` : ""} Answers
	pause while it loads.
</Confirm>
<Confirm
	bind:open={askingRemove}
	title="Remove {removing?.title || removing?.name}?"
	action="Remove"
	destructive
	onconfirm={() => {
		if (removing) void run.start(`${path(removing)}/remove`)
	}}
>
	It's removed from this node.
</Confirm>
