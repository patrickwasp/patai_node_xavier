<!-- An app's APIs, each on or off, with the model it runs and how its service is doing. -->
<script lang="ts">
	import { Button } from "#lib/components/ui/button/index.ts"
	import type { JobRun } from "#lib/state/work.svelte.ts"
	import { tones } from "#lib/tones.ts"
	import type { App, AppAPI, WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"
	import JobResult from "./JobResult.svelte"

	let { app, info, run }: { app: App; info: WorkloadStatus; run: JobRun } = $props()

	const isOn = (item: AppAPI) => Boolean(item.always || app.apis_on.includes(item.name))

	function words(item: AppAPI): string {
		const on = isOn(item)
		const stack = info.stacks.find((candidate) => candidate.name === item.service)
		const model =
			stack?.models.find((candidate) => candidate.in_use) ??
			(stack && !stack.one_model ? stack.models.find((m) => m.kept) : undefined)
		const service = stack?.services[0]
		// Each running computer is <person>/<computer>: a person with three is one person.
		const people = new Set((info.people?.[item.service] ?? []).map((name) => name.split("/")[0])).size
		return [
			!app.key && item.routes.join(", "),
			model && (model.title || model.name),
			app.on &&
				on &&
				item.person &&
				(people ? `Running for ${people} ${people === 1 ? "person" : "people"}` : "Running for nobody now"),
			app.on &&
				on &&
				!item.person &&
				service &&
				(service.state === "running" ? (service.healthy ? "answering" : "not answering yet") : "not running"),
		]
			.filter(Boolean)
			.join(" · ")
	}

	const path = (item: AppAPI) =>
		`/api/v1/apps/${encodeURIComponent(app.name)}/apis/${encodeURIComponent(item.name)}`
	const job = $derived(run.job)
</script>

<ul class="grid divide-y">
	{#each app.apis as item (item.name)}
		{@const on = isOn(item)}
		<li class="grid gap-2 py-2 first:pt-0 last:pb-0 sm:flex sm:items-start sm:justify-between">
			<div class="grid min-w-0 gap-0.5">
				<span class="font-medium"
					>{item.title}<span class={cn("ml-2 text-xs font-normal", on ? tones.good.text : "text-muted-foreground")}
						>{item.always ? "Always on" : on ? "On" : "Off"}</span
					></span
				>
				<span class="text-xs wrap-anywhere text-muted-foreground">{words(item)}</span>
				{#if item.about}<span class="text-xs text-muted-foreground">{item.about}</span>{/if}
			</div>
			{#if !item.always}
				<Button
					size="sm"
					variant="outline"
					class="shrink-0"
					disabled={run.busy}
					onclick={() => void run.start(`${path(item)}/${on ? "off" : "on"}`)}
				>
					{on ? "Turn off" : "Turn on"}
				</Button>
			{/if}
		</li>
	{/each}
	{#if job?.kind.startsWith("app-api-") && job.target.startsWith(`${app.name}/`)}<JobResult {job} />{/if}
</ul>
