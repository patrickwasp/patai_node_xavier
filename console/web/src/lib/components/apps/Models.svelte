<!-- A service's models, each to use, download or remove. Adding one is AddModel, beside it. Use asks first: the one model a
     service runs is every app's that uses it, and its answers pause while it loads. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import * as AlertDialog from "#lib/components/ui/alert-dialog/index.ts"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { modelState } from "#lib/apps.ts"
	import { bytes } from "#lib/format.ts"
	import type { JobRun } from "#lib/state/work.svelte.ts"
	import { tones } from "#lib/tones.ts"
	import type { WorkloadModel, WorkloadStack } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"
	import RemoveModel from "./RemoveModel.svelte"

	let { stack, run }: { stack: WorkloadStack; run: JobRun } = $props()

	let using = $state<WorkloadModel | null>(null)

	const base = $derived(`/api/v1/workloads/${encodeURIComponent(stack.name)}/models`)
	const path = (model: WorkloadModel) => `${base}/${encodeURIComponent(model.name)}`
	const words = (model: WorkloadModel) =>
		[
			model.title ? model.name : null,
			model.own ? (model.source ? `yours, from ${model.source}` : "yours, uploaded") : null,
			modelState(model),
		]
			.filter(Boolean)
			.join(" · ")
</script>

{#if stack.models.length === 0}
	<Muted>None yet.</Muted>
{:else}
	<ul class="grid divide-y">
		{#each stack.models as model (model.name)}
			<li class="grid gap-2 py-2 first:pt-0 last:pb-0 sm:flex sm:items-start sm:justify-between">
				<div class="grid min-w-0 gap-0.5">
					<span class="font-medium wrap-anywhere"
						>{model.title || model.name}{#if model.in_use}<span class={cn("ml-2 text-xs font-normal", tones.good.text)}
								>In use</span
							>{/if}</span
					>
					<span class="text-xs wrap-anywhere text-muted-foreground">{words(model)}</span>
				</div>
				<!-- The one model a service runs goes only once another is chosen; one of many can go at any time. -->
				{#if !(model.in_use && stack.one_model)}
					<div class="flex shrink-0 gap-1.5">
						{#if stack.one_model}
							<Button size="sm" variant="outline" disabled={run.busy} onclick={() => (using = model)}>
								Use
							</Button>
						{/if}
						{#if !model.here && !model.partial}
							<Button size="sm" variant="outline" disabled={run.busy} onclick={() => void run.start(`${path(model)}/fetch`)}>
								Download
							</Button>
						{/if}
						{#if model.here || model.kept || model.own}
							<RemoveModel
								name={model.title || model.name}
								disabled={run.busy}
								onconfirm={() => void run.start(`${path(model)}/remove`)}
							/>
						{/if}
					</div>
				{/if}
			</li>
		{/each}
	</ul>
{/if}

<AlertDialog.Root bind:open={() => using !== null, (open) => !open && (using = null)}>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Use {using?.title || using?.name}?</AlertDialog.Title>
			<AlertDialog.Description>
				For every app that uses {stack.title}.{using && !using.here ? ` It downloads ${bytes(using.size - (using.partial ?? 0))} first.` : ""} Answers
				pause while it loads.
			</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				onclick={() => {
					const model = using
					using = null
					if (model) void run.start(`${path(model)}/use`)
				}}>Use</AlertDialog.Action
			>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
