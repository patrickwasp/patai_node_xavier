<!-- Status: what needs the owner, if anything does, then four figures and the way to the machinery (patai_docs
     design/node-ui/status-plan.md). With nothing to do it says nothing about it. It changes when the node's report does,
     once a minute; what changes by the second is on Machine. -->
<script lang="ts">
	import { untrack } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import Figures, { type Figure } from "#lib/components/list/Figures.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import NeedRow from "#lib/components/list/NeedRow.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { TODAY } from "#lib/apps.ts"
	import { bytes, duration } from "#lib/format.ts"
	import { reportedLine } from "#lib/needs.ts"
	import { fanWords, powerWords, readStatus } from "#lib/report.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { needs } from "#lib/state/needs.svelte.ts"
	import { shortTime } from "#lib/system.ts"
	import type { Resources, UsageAnswer } from "#lib/types.ts"
	import { compact, number, tokensOf } from "#lib/usage.ts"

	const raw = resource<unknown>("/api/v1/status")
	const load = resource<Resources>("/api/v1/resources")
	const today = resource<UsageAnswer>(TODAY)
	const status = $derived(raw.data === undefined ? null : readStatus(raw.data))
	const report = $derived(status?.report ?? null)
	const list = $derived(needs())

	// The memory and today's use are as old as the report: asked for again when a new one comes.
	let seen = untrack(() => report?.generated)
	$effect(() => {
		const generated = report?.generated
		if (generated === seen) return
		seen = generated
		void load.refresh()
		void today.refresh()
	})

	/** Memory this full means an app may be refused a start. */
	const MEMORY_FULL = 0.92
	const memoryFigure = (m: Resources): Figure =>
		m.memory_used / m.memory_total >= MEMORY_FULL
			? ["Memory", bytes(m.memory_used), `${bytes(Math.max(0, m.memory_total - m.memory_used))} left`, "warn"]
			: ["Memory", bytes(m.memory_used), `of ${bytes(m.memory_total)}`]
	const cells = $derived.by((): Figure[] => {
		const memory = load.data
		const disk = report?.disks.find(({ key }) => key === "data")?.disk
		const total = today.data?.total
		return [
			memory ? memoryFigure(memory) : ["Memory", "–", "Not reported"],
			["Disk", disk ? bytes(disk.used) : "–", disk ? `of ${bytes(disk.size)}` : "Not reported"],
			["Requests today", total ? number(total.requests) : "–", total ? `${compact(tokensOf(total))} tokens` : "Not reported"],
			["Up for", report?.uptime == null ? "–" : duration(report.uptime), report?.release ?? undefined],
		]
	})
	const machine = $derived(
		report
			? [
					report.cpuC === null ? null : `${Math.round(report.cpuC)} °C`,
					fanWords(report.fanPwm) && `Fan ${fanWords(report.fanPwm)!.toLowerCase()}`,
					powerWords(report),
				]
					.filter(Boolean)
					.join(" · ")
			: null,
	)
</script>

<PageHead title="Status" />
{#if status === null}
	<Empty title="Can't read the node's status">
		{raw.error}
		{#snippet action()}<button type="button" class="underline underline-offset-4" onclick={() => raw.refresh()}>Try again</button>{/snippet}
	</Empty>
{:else}
	{#if raw.error}<ErrorNote error="{raw.error} These are the last figures it sent." />{/if}
	{#if list.length > 0}
		<div aria-live="polite">
			<Section title="Needs you">
				<List>
					{#each list as need (need.id + need.what)}<NeedRow {need} />{/each}
				</List>
			</Section>
		</div>
	{/if}
	{#if report}
		<Figures {cells} />
		<List><ListRow href="/status/machine/" name="Machine" sub={machine} /></List>
	{:else}
		<Empty title="No report yet" />
	{/if}
	<Note>{reportedLine(report, status.age, shortTime)}</Note>
{/if}
