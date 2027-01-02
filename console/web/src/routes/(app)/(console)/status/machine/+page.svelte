<!-- Machine: the node's load as it is now, its temperatures, storage, addresses and software. The load is asked for every
     3 s while it's live, the only figures in the console that move by themselves. -->
<script lang="ts">
	import { untrack } from "svelte"
	import Empty from "#lib/components/list/Empty.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import Figures from "#lib/components/list/Figures.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Segmented from "#lib/components/list/Segmented.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import { bytes, capitalise, duration } from "#lib/format.ts"
	import { DISK_FULL } from "#lib/needs.ts"
	import { fanWords, powerWords, readStatus } from "#lib/report.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { NETWORK } from "#lib/state/network.svelte.ts"
	import { has } from "#lib/state/node.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import StateText from "#lib/components/list/StateText.svelte"
	import type { NetworkStatus, Resources } from "#lib/types.ts"

	const raw = resource<unknown>("/api/v1/status")
	const load = resource<Resources>("/api/v1/resources")
	const network = resource<NetworkStatus>(NETWORK)
	const report = $derived(raw.data === undefined ? null : readStatus(raw.data).report)
	let live = $state<"live" | "paused">("live")
	$effect(() => {
		if (live === "live") return untrack(() => every(() => load.refresh(), 3_000))
	})

	const percent = (value: number | null) => (value === null ? "–" : `${Math.round(value)}%`)
	const celsius = (value: number | null) => (value === null ? "Not reported" : `${Math.round(value)} °C`)
	const cells = $derived.by((): [string, string, string?][] => {
		const l = load.data
		if (!l) return []
		const cells: [string, string, string?][] = [
			["Processor", percent(l.cpu_percent)],
			["Graphics", percent(l.gpu_percent)],
			["Memory", bytes(l.memory_used), l.gpu_memory === null || l.gpu_memory_total ? `of ${bytes(l.memory_total)}` : `${bytes(l.gpu_memory)} graphics`],
		]
		if (l.gpu_memory_total) cells.push(["Graphics memory", bytes(l.gpu_memory ?? 0), `of ${bytes(l.gpu_memory_total)}`])
		if (l.swap_total > 0) cells.push(["Swap", bytes(l.swap_used), `of ${bytes(l.swap_total)}`])
		return cells
	})
	const slotWords = (name: string, state: string | null) =>
		report?.bootedSlot === name ? (state === "bad" ? "In use, marked as failed" : "In use") : state === "bad" ? "Can't start" : report?.primarySlot === name ? "Starts next" : "Ready"
</script>

<PageHead title="Machine">
	{#snippet action()}
		<Segmented
			label="Figures"
			value={live}
			options={[
				["live", "Live"],
				["paused", "Paused"],
			]}
			onchange={(next) => (live = next)}
		/>
	{/snippet}
</PageHead>
{#if cells.length}<Figures {cells} />{:else}<Empty title="The node's load isn't known" />{/if}
{#if report}
	<Section title="Temperature">
		<List>
			<Fact label="Processor" value={celsius(report.cpuC)} />
			<Fact label="Graphics" value={celsius(report.gpuC)} />
			{#if has("board-temperature")}<Fact label="Board" value={celsius(report.boardC)} />{/if}
			{#if has("fan")}<Fact label="Fan" value={fanWords(report.fanPwm) ?? "Not reported"} />{/if}
			{#if has("power-mode")}<ListRow href="/system/power/" name="Power mode" value={powerWords(report)} />{/if}
		</List>
	</Section>
	<Section title="Storage">
		<List>
			{#each report.disks as { key, label, disk } (key)}
				<ListRow name={label} value="{bytes(disk.used)} of {bytes(disk.size)}">
					{#snippet sub()}
						<StateText
							level={disk.used / disk.size >= DISK_FULL ? "warn" : "unknown"}
							text="{bytes(Math.max(0, disk.size - disk.used))} left"
						/>
					{/snippet}
				</ListRow>
			{:else}
				<Fact label="Disks" value="Not reported" />
			{/each}
		</List>
	</Section>
	<Section title="Network">
		<List>
			{#each network.data?.ports.filter((port) => port.interface) ?? [] as port (port.id)}
				<ListRow href="/system/network/{port.id}/" name={port.label} value={port.carrier ? (port.addresses[0] ?? "No address") : "No cable"} />
			{/each}
		</List>
	</Section>
	<Section title="Software">
		<List>
			<ListRow href="/updates/" name="Release" value={report.release} />
			<Fact label="Up for" value={report.uptime === null ? null : capitalise(duration(report.uptime))} />
			{#if report.failed.length > 0}<Fact label="Stopped" value={report.failed.join(" ")} mono />{/if}
			{#each report.slots as slot (slot.name)}<Fact label="Copy {slot.name}" value={slotWords(slot.name, slot.state)} />{/each}
		</List>
	</Section>
{/if}
