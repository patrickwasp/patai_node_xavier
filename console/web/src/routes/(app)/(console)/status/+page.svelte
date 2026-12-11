<!-- The node's status, for an owner running it: the console's first page. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import DomainBanner from "#lib/components/status/DomainBanner.svelte"
	import Manage from "#lib/components/status/Manage.svelte"
	import Meter from "#lib/components/status/Meter.svelte"
	import Rollbacks from "#lib/components/status/Rollbacks.svelte"
	import { bytes, capitalise, duration, when } from "#lib/format.ts"
	import { assess, DISK_FULL, DISK_WARN, isStale } from "#lib/health.ts"
	import { appTitle, powerLabel } from "#lib/labels.ts"
	import { readStatus, type Report } from "#lib/report.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title } from "#lib/state/node.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import { tones } from "#lib/tones.ts"
	import type { Resources } from "#lib/types.ts"
	import { checkShown } from "#lib/updates.ts"
	import { cn } from "#lib/utils.ts"

	// A node takes a little while to reach a time server after a boot, and that isn't worth a warning.
	const CLOCK_GRACE_S = 300
	/** Memory this full is worth a look, and this full means a start is likely to be refused. */
	const MEMORY_WARN = 0.8
	const MEMORY_FULL = 0.92
	const MISSING = "Not reported"

	const raw = resource<unknown>("/api/v1/status")
	const load = resource<Resources>("/api/v1/resources")
	// The report comes by event when patai-report writes one; the load changes by the second, so it's asked for while
	// the page is open.
	$effect(() => every(() => load.refresh(), 3_000))

	const status = $derived(raw.data === undefined ? null : readStatus(raw.data))
	const report = $derived(status?.report ?? null)
	const health = $derived(status ? assess(status) : null)

	function workloadSummary(workload: Report["workload"]): { text: string; level: "good" | "warn" | "unknown" } {
		if (workload === null) return { text: MISSING, level: "unknown" }
		if (!workload.stack || workload.state === "stopped") return { text: "None on", level: "unknown" }
		if (workload.state === "partly running") return { text: "Partly running", level: "warn" }
		if (workload.state !== "running") return { text: capitalise(workload.state ?? "unknown"), level: "unknown" }
		if (workload.healthy === true) return { text: "Running and answering", level: "good" }
		if (workload.healthy === false) return { text: "Running, but not answering", level: "warn" }
		return { text: "Running", level: "unknown" }
	}
	const celsius = (value: number | null) => (value === null ? null : `${Math.round(value)}°C`)
	const percent = (value: number | null) => (value === null ? "–" : `${Math.round(value)}%`)
	const slotState = (state: string | null) => (state === null ? "Unknown" : state === "bad" ? "Failed" : capitalise(state))
</script>

<svelte:head><title>{title("Status")}</title></svelte:head>

{#snippet reading(label: string, value: string | null)}
	<div class="grid gap-0.5">
		<dt class="text-xs text-muted-foreground">{label}</dt>
		<dd class="text-lg font-medium tabular-nums">{value ?? "–"}</dd>
	</div>
{/snippet}

{#if status === null}
	<ErrorNote error={raw.error} />
{:else}
	<PageTitle>Status</PageTitle>
	{#if health && health.level !== "good"}
		{@const tone = tones[health.level]}
		<section aria-live="polite" class={cn("flex items-center gap-4 rounded-xl border p-4", tone.box)}>
			<span class={cn("grid size-12 shrink-0 place-items-center rounded-full", tone.solid)}>
				<tone.icon aria-hidden="true" class="size-7" />
			</span>
			<div class="grid min-w-0 gap-0.5">
				<p class="text-lg leading-tight font-semibold">{health.title}</p>
				{#if health.detail}<p class="text-sm">{health.detail}</p>{/if}
			</div>
		</section>
	{/if}
	<DomainBanner />
	{#if raw.error}<ErrorNote error="{raw.error} These are the last numbers it sent." />{/if}
	{#if isStale(status) && status.age !== null}
		<Notice level="warn" title="These numbers are out of date">Last reported {duration(status.age)} ago.</Notice>
	{/if}
	{#if report?.clockSynced === false && !report.clockSet && (report.uptime ?? 0) > CLOCK_GRACE_S}
		<Notice level="unknown">
			The node doesn't know the date. <a href="/system/#clock" class="underline underline-offset-4">Set its clock</a>
		</Notice>
	{/if}
	{#if report}
		{@const app = workloadSummary(report.workload)}
		{@const fan = report.fanPwm === null ? null : `${Math.round((report.fanPwm / 255) * 100)}%`}
		{@const power = report.powerModeName
			? powerLabel(report.powerModeName)
			: report.powerModeId === null
				? null
				: `Mode ${report.powerModeId}`}
		{@const switching = report.primarySlot && report.bootedSlot && report.primarySlot !== report.bootedSlot}
		{@const check = report.lastCheck}
		{@const checked = checkShown(report.channel, check)}
		<div class="grid items-start gap-4 md:grid-cols-2">
			<div class="grid content-start gap-4">
				<Rollbacks {report} />
				<Panel title="App">
					{#snippet action()}<Manage href="/apps/" />{/snippet}
					<dl class="grid gap-1.5">
						{#if report.workload?.stack}
							<Row label={report.workload.apps.length > 1 ? "On" : "Name"}>
								{(report.workload.apps.length > 0 ? report.workload.apps : [report.workload.stack]).map(appTitle).join(", ")}
							</Row>
						{/if}
						<Row label="State"><span class={tones[app.level].text}>{app.text}</span></Row>
					</dl>
				</Panel>
				<Panel title="Software">
					{#snippet action()}<Manage href="/updates/" />{/snippet}
					{#if switching}<Notice level="good" title="Slot {report.primarySlot} starts at the next restart" />{/if}
					<dl class="grid gap-1.5">
						<Row label="Release">{report.release ?? MISSING}</Row>
						<Row label="Up for">{report.uptime != null ? duration(report.uptime) : MISSING}</Row>
						{#each report.slots as slot (slot.name)}
							<Row label="Slot {slot.name}">
								{#if slot.name === report.bootedSlot}<span class="text-muted-foreground">{"In use · "}</span>{/if}<span
									class={slot.state === "bad" ? "text-destructive" : undefined}>{slotState(slot.state)}</span
								>
							</Row>
						{/each}
						{#if checked.kind === "no-channel"}
							<Row label="Updates"><span class="text-muted-foreground">No update channel set</span></Row>
						{:else}
							<Row label="Last check">{check ? (when(check.time) ?? "Time unknown") : MISSING}</Row>
						{/if}
						{#if checked.kind === "failed"}
							<Row label="Result">
								<span class="text-warn-text">{checked.detail ? `Failed: ${checked.detail}` : "Failed"}</span>
							</Row>
							{#if report.lastSuccess}<Row label="Last worked">{when(report.lastSuccess)}</Row>{/if}
						{:else if checked.kind === "ok"}
							<Row label="Result">{checked.detail ? capitalise(checked.detail) : check?.ok ? "OK" : MISSING}</Row>
						{/if}
					</dl>
				</Panel>
			</div>
			<div class="grid content-start gap-4">
				<Panel title="Load">
					{#if !load.data}
						<Muted>{load.error ? MISSING : "Reading…"}</Muted>
					{:else}
						{@const l = load.data}
						<Meter label="Processor" share={(l.cpu_percent ?? 0) / 100} text={percent(l.cpu_percent)} />
						<Meter label="Graphics" share={(l.gpu_percent ?? 0) / 100} text={percent(l.gpu_percent)} />
						<Meter
							label="Memory"
							share={l.memory_used / Math.max(l.memory_total, 1)}
							text="{bytes(l.memory_used)} of {bytes(l.memory_total)}"
							warn={MEMORY_WARN}
							full={MEMORY_FULL}
						/>
						<dl class="grid gap-1.5">
							{#if l.gpu_memory !== null}<Row label="Of which GPU">{bytes(l.gpu_memory)}</Row>{/if}
							{#if l.swap_used > 0}<Row label="Swap">{`${bytes(l.swap_used)} of ${bytes(l.swap_total)}`}</Row>{/if}
						</dl>
					{/if}
				</Panel>
				<Panel title="Temperature and power">
					{#snippet action()}<Manage href="/system/#power" />{/snippet}
					<dl class="grid grid-cols-3 gap-3">
						{@render reading("Processor", celsius(report.cpuC))}
						{@render reading("Graphics", celsius(report.gpuC))}
						{@render reading("Board", celsius(report.boardC))}
					</dl>
					<dl class="grid gap-1.5">
						<Row label="Fan">{fan ?? MISSING}</Row>
						<Row label="Power mode">{power ?? MISSING}</Row>
					</dl>
				</Panel>
				<Panel title="Storage">
					{#snippet action()}<Manage href="/system/#disk" />{/snippet}
					{#if report.disks.length === 0}<Muted>{MISSING}</Muted>{/if}
					{#each report.disks as { key, label, disk } (key)}
						<Meter
							{label}
							share={disk.used / disk.size}
							text="{bytes(disk.used)} of {bytes(disk.size)}"
							warn={DISK_WARN}
							full={DISK_FULL}
						/>
					{/each}
					{#if report.nvmePresent !== null}
						<dl>
							<Row label="NVMe drive">
								{#if report.nvmePresent}Present{:else}<span class="text-warn-text">Not found</span>{/if}
							</Row>
						</dl>
					{/if}
				</Panel>
				<Panel title="Network">
					{#snippet action()}<Manage href="/system/#network" />{/snippet}
					{#if report.addresses.length === 0}
						<Muted>{MISSING}</Muted>
					{:else}
						<dl class="grid gap-1.5">
							{#each report.addresses as { name, address } (`${name}-${address}`)}
								<Row label={name ?? "Address"}><span class="font-mono text-sm">{address}</span></Row>
							{/each}
						</dl>
					{/if}
				</Panel>
			</div>
		</div>
	{/if}
{/if}
