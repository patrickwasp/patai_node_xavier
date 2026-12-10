<!-- One of the node's logs: which, which start, warnings only, a find, and following it as it's written. The first look
     comes with the page; each later choice is a new look, and ends following the old one. -->
<script lang="ts">
	import { page } from "$app/state"
	import Pause from "@lucide/svelte/icons/pause"
	import Play from "@lucide/svelte/icons/play"
	import { untrack } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { appTitle, logSource } from "#lib/labels.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { LogEntry, LogIndex, LogPage } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"
	import { asked, bootLabel, COUNTS, EPOCH, KEEP, linesPath, type Look, lookQuery, stackOf, timeFormat } from "./logs.ts"
	import Select from "./Select.svelte"

	type Follow = { state: "off" } | { state: "on" } | { state: "lost" } | { state: "ended"; reason: string }

	const index = resource<LogIndex>("/api/v1/logs")
	const status = resource<unknown>("/api/v1/status")
	// A link can open an app's output: /logs/?source=output&app=<app>. Read once, as the page comes.
	const from = untrack(() => asked(page.url.searchParams))
	const linked = from.linked

	let source = $state(from.output ? "output" : "all")
	let boot = $state("")
	let important = $state(false)
	let count = $state(COUNTS[0])
	let search = $state("")
	const stack = $derived(stackOf(linked, status.data))
	const output = $derived(source === "output")
	const current = $derived(boot === "" || output)
	const look = $derived<Look>({ important, output, stack, boot })

	// The first look came with the page, as it is now (its +page.ts waited for it).
	let lines = $state.raw<LogPage | null>(
		untrack(() =>
			output && !stack
				? { entries: [], cursor: "", more: false }
				: (resource<LogPage>(linesPath(source, count, look)).data ?? null),
		),
	)
	let busy = $state(false)
	let error = $state<string | null>(null)
	let follow = $state<Follow>({ state: "off" })
	let paused = $state(false)
	let box = $state<HTMLOListElement>()
	let stream: EventSource | null = null
	// Whether the list keeps to its newest line: it does unless someone has scrolled up.
	let stick = true
	// Only the latest look is shown, however the answers come back.
	let latest = 0
	let showing = untrack(() => (lines ? `${source}?${lookQuery({}, look)}` : ""))

	function stopFollowing(next: Follow = { state: "off" }) {
		stream?.close()
		stream = null
		follow = next
	}

	// Another log's lines go as soon as it's chosen, so nothing follows from a cursor that isn't this log's.
	async function load() {
		const which = `${source}?${lookQuery({}, look)}`
		const at = ++latest
		if (which !== showing) lines = null
		if (output && !stack) {
			showing = which
			lines = { entries: [], cursor: "", more: false }
			return
		}
		busy = true
		error = null
		try {
			const next = await api<LogPage>(linesPath(source, count, look))
			if (at !== latest) return
			stick = true
			showing = which
			lines = next
		} catch (failure) {
			if (at === latest) error = plainError(failure)
		} finally {
			if (at === latest) busy = false
		}
	}

	// A new choice is a new look, and ends following the old one. The first is already here, unless it failed.
	let started = false
	$effect(() => {
		void [source, count, important, boot, stack]
		untrack(() => {
			if (!started) {
				started = true
				if (lines) return
			}
			stopFollowing()
			void load()
		})
	})

	$effect(() => () => stream?.close())

	function startFollowing(after: string) {
		stream?.close()
		const events = new EventSource(`/api/v1/logs/${source}/follow?${lookQuery({ after }, look)}`)
		stream = events
		follow = { state: "on" }
		events.addEventListener("entry", (event) => {
			const entry = JSON.parse((event as MessageEvent<string>).data) as LogEntry
			stick = !box || box.scrollHeight - box.scrollTop - box.clientHeight < 48
			if (!lines) return
			const entries = [...lines.entries, entry]
			lines = { ...lines, entries: entries.slice(-KEEP), cursor: entry.cursor ?? lines.cursor }
		})
		events.addEventListener("gap", () => {
			if (lines) lines = { ...lines, gap: true }
		})
		events.addEventListener("end", (event) => {
			const reason = JSON.parse((event as MessageEvent<string>).data) as string
			events.close()
			stream = null
			follow = { state: "ended", reason }
		})
		events.onopen = () => (follow = { state: "on" })
		events.onerror = () => {
			// It tries again by itself, from the last line it had, unless the node said no.
			if (events.readyState === EventSource.CLOSED) {
				stream = null
				follow = { state: "ended", reason: "refused" }
			} else {
				follow = { state: "lost" }
			}
		}
	}

	// Hidden, it stops asking the node, and carries on from where it was when it's back.
	$effect(() => {
		function changed() {
			if (document.hidden && stream) {
				stream.close()
				stream = null
				paused = true
			} else if (!document.hidden && paused) {
				paused = false
				if (lines) startFollowing(lines.cursor || (output ? EPOCH : ""))
			}
		}
		document.addEventListener("visibilitychange", changed)
		return () => document.removeEventListener("visibilitychange", changed)
	})

	$effect(() => {
		void lines
		if (stick && box) box.scrollTop = box.scrollHeight
	})

	const about = $derived(logSource(source))
	const sources = $derived((index.data?.sources ?? []).map((each) => ({ value: each.id, label: logSource(each.id).label })))
	const boots = $derived(
		(index.data?.boots ?? []).map((each) => ({ value: each.index === 0 ? "" : each.id, label: bootLabel(each) })),
	)
	const needle = $derived(search.trim().toLowerCase())
	const shown = $derived(
		(lines?.entries ?? []).filter(
			(entry) => !needle || `${entry.ident ?? ""} ${entry.message}`.toLowerCase().includes(needle),
		),
	)
	const followFrom = $derived(lines?.cursor || (output ? EPOCH : ""))
	const canFollow = $derived(current && !!lines && !!followFrom && !(output && !stack))
	const ended = $derived(follow.state === "ended" ? follow.reason : null)
</script>

{#snippet following()}
	{#if follow.state === "on" || follow.state === "lost"}
		<Button variant="outline" size="sm" onclick={() => stopFollowing()}>
			<Pause aria-hidden="true" />
			Stop following
		</Button>
	{:else}
		<Button variant="outline" size="sm" onclick={() => startFollowing(followFrom)}>
			<Play aria-hidden="true" />
			Follow
		</Button>
	{/if}
{/snippet}

{#snippet line(entry: LogEntry)}
	{@const at = new Date(entry.time_us / 1000)}
	{@const who = entry.ident ?? entry.stream ?? ""}
	<li
		class={cn(
			"grid gap-x-2 px-1 py-0.5 sm:grid-cols-[auto_1fr] sm:py-px",
			entry.priority <= 3 && "text-destructive",
			entry.priority === 4 && "text-warn-text",
		)}
	>
		<time datetime={at.toISOString()} title={at.toString()} class="text-muted-foreground tabular-nums"
			>{timeFormat.format(at)}</time
		>
		<!-- prettier-ignore -->
		<span class="min-w-0 break-words whitespace-pre-wrap">{#if who}<span class="text-muted-foreground">{who}{entry.pid ? `[${entry.pid}]` : ""}:{" "}</span>{/if}{entry.message}</span>
	</li>
{/snippet}

<Panel title={about.label} action={canFollow ? following : undefined}>
	<ErrorNote error={index.error} />
	<div class="grid gap-3 sm:grid-cols-2">
		<Select label="Log" value={source} onchange={(value) => (source = value)} options={sources} disabled={!index.data} />
		<Select
			label="Start"
			value={output ? "" : boot}
			onchange={(value) => (boot = value)}
			options={boots.length ? boots : [{ value: "", label: "This start" }]}
			disabled={!index.data || output}
		/>
	</div>
	<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
		{#if !output}
			<Label class="font-normal">
				<Checkbox bind:checked={important} />
				Only warnings and errors
			</Label>
		{/if}
		<Input
			type="search"
			aria-label="Find in these lines"
			placeholder="Find in these lines"
			bind:value={search}
			class="h-8 min-w-0 flex-1 basis-48"
		/>
	</div>
	{#if about.hint}<Muted>{about.hint}</Muted>{/if}
	{#if output && !stack}<Muted>No app has been turned on, so there's nothing it printed.</Muted>{/if}
	{#if output && lines?.absent === "disk"}<Muted>The data disk isn't in use, so no app is.</Muted>{/if}
	{#if output && lines?.absent === "container"}
		<Muted>{appTitle(stack ?? "")} has no output now: it goes when the app is turned off.</Muted>
	{/if}
	{#if lines?.gap}<Notice level="warn">Some lines came and went faster than this page could follow them.</Notice>{/if}
	<ErrorNote {error} />
	{#if follow.state === "lost"}<Notice level="warn">Lost the node for a moment. Trying again…</Notice>{/if}
	{#if ended !== null}
		<Muted>
			{ended === "time"
				? "Stopped following after 30 minutes. Follow again to carry on."
				: ended === "login"
					? "Stopped following: you're signed out."
					: "The node stopped following. Too many may be following logs on it now."}
		</Muted>
	{/if}
	{#if paused}<Muted>Paused while this page is hidden.</Muted>{/if}
	{#if !lines && busy}
		<div role="status" class="flex justify-center py-8">
			<Spinner />
			<span class="sr-only">Loading</span>
		</div>
	{/if}
	{#if lines}
		<ol
			bind:this={box}
			aria-label="Log lines"
			class="max-h-[65svh] overflow-auto rounded-lg border bg-muted/30 p-2 font-mono text-xs leading-relaxed"
		>
			{#if shown.length === 0}
				<li class="p-2 text-muted-foreground">{needle ? "No line has that in it." : "Nothing here."}</li>
			{/if}
			{#each shown as entry}{@render line(entry)}{/each}
		</ol>
		<div class="flex flex-wrap items-center justify-between gap-2">
			<p class="text-xs text-muted-foreground">
				{needle ? `${shown.length} of ${lines.entries.length} lines` : `${lines.entries.length} lines`}, oldest first, in
				this browser's time by the node's clock.
			</p>
			{#if lines.more && count < COUNTS[COUNTS.length - 1] && follow.state !== "on"}
				<Button
					variant="outline"
					size="sm"
					disabled={busy}
					onclick={() => (count = COUNTS[COUNTS.indexOf(count) + 1])}
				>
					{busy ? "Loading…" : "Show older lines"}
				</Button>
			{/if}
		</div>
	{/if}
</Panel>
