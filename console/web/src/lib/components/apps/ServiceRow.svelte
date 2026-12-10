<!-- A service an app runs: its state, health, image, time up, memory and restarts. -->
<script lang="ts">
	import Row from "#lib/components/Row.svelte"
	import { SERVICE_STATES } from "#lib/apps.ts"
	import { bytes, capitalise, duration } from "#lib/format.ts"
	import type { Level } from "#lib/health.ts"
	import { tones } from "#lib/tones.ts"
	import type { WorkloadService } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	let { app, title, note, service }: { app: string; title: string; note?: string; service: WorkloadService } = $props()

	const running = $derived(service.state === "running")
	const level: Level = $derived(!running ? "unknown" : service.healthy === false ? "warn" : "good")
	const health = $derived(running ? (service.healthy ? "answering" : "not answering yet") : null)
	const since = $derived(service.started_at ? (Date.now() - Date.parse(service.started_at)) / 1000 : null)
	const memory = $derived(
		[
			service.memory !== null && `${bytes(service.memory)} of its own`,
			service.gpu_memory !== null && `${bytes(service.gpu_memory)} GPU`,
		].filter(Boolean),
	)
</script>

<li class="grid gap-1 py-2 first:pt-0 last:pb-0">
	<div class="flex items-baseline justify-between gap-3">
		<span class="font-medium">{title}</span>
		<span class={cn("shrink-0 text-sm", tones[level].text)}
			>{SERVICE_STATES[service.state] ?? capitalise(service.state)}{health ? `, ${health}` : ""}</span
		>
	</div>
	{#if note}<p class="text-xs text-muted-foreground">{note}</p>{/if}
	<dl class="grid gap-1 text-sm">
		<Row label="Image"><span class="font-mono text-xs wrap-anywhere">{service.image}</span></Row>
		{#if since !== null && since > 0}<Row label="Up for">{duration(since)}</Row>{/if}
		{#if memory.length > 0}<Row label="Memory">{memory.join(", ")}</Row>{/if}
		{#if service.restarts > 0}<Row label="Restarts">{service.restarts}</Row>{/if}
	</dl>
	{#if running}
		<a
			href="/logs/?source=output&app={encodeURIComponent(app)}"
			class="text-sm text-muted-foreground underline underline-offset-4">What it printed</a
		>
	{/if}
</li>
