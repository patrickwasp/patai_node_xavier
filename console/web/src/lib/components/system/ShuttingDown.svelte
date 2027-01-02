<!-- Following a shutdown: over the whole page, when to unplug the node and what happens if nobody does, or why it couldn't
     shut down. Gone with its page. -->
<script lang="ts">
	import { onDestroy } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { signInPage } from "#lib/state/api.ts"
	import { clock as countdown } from "#lib/state/network.svelte.ts"
	import { has } from "#lib/state/node.svelte.ts"
	import { clockTime } from "#lib/system.ts"
	import { type Shutdown, type Stage, UNPLUG_BY_S, UNSURE_WAIT_S } from "./shutdown.svelte.ts"

	let { shutdown }: { shutdown: Shutdown } = $props()
	onDestroy(() => shutdown.dispose())
	const since = $derived(shutdown.since)
	// A node that switches itself off stays off; any other has to be unplugged before its watchdog starts it again.
	const off = has("power-off")

	// Ticks once a second while it's shown.
	let now = $state(Date.now())
	$effect(() => {
		if (!shutdown.stage) return
		const timer = setInterval(() => (now = Date.now()), 1_000)
		return () => clearInterval(timer)
	})

	const gone = $derived(since === null ? 0 : Math.max(0, (now - since) / 1000))
	// The page re-renders each second, which can be ahead of the stage the last look set.
	const shown = $derived.by<Stage | null>(() => {
		const { stage } = shutdown
		return !off && (stage === "unplug" || stage === "unsure") && gone >= UNPLUG_BY_S ? "restarting" : stage
	})
	const words = $derived.by(() => {
		if (!shown) return null
		const until = since === null ? 0 : since + UNPLUG_BY_S * 1000
		const deadline = off
			? "Its power button starts it again."
			: `Unplug it by ${clockTime(until)}, in ${countdown(UNPLUG_BY_S - gone)}. If it's still plugged in after that, it starts again by itself.`
		const all: Record<Stage, { title: string; text: string }> = {
			stopping: { title: "The node is shutting down", text: off ? "Stopping apps." : "Stopping apps. This page will say when to unplug it." },
			finishing: {
				title: "The node is nearly stopped",
				text: "Its console has stopped, and the rest is finishing. Don't unplug it yet.",
			},
			unplug: { title: off ? "The node is off" : "The node has stopped: you can unplug it", text: deadline },
			unsure: {
				title: "This page lost touch with the node",
				text:
					gone < UNSURE_WAIT_S
						? `It may have lost the network, so it can't see the node stop. Wait ${countdown(UNSURE_WAIT_S - gone)} before unplugging it.`
						: `It should have stopped by now. ${deadline}`,
			},
			restarting: {
				title: "If it's still plugged in, the node is starting again",
				text: "Its watchdog starts a stopped node after about two minutes. To unplug it, shut it down again once it's back.",
			},
			back: { title: "The node has started again", text: "Sign in to use it." },
		}
		return all[shown]
	})
	const waiting = $derived(
		shown === "stopping" || shown === "finishing" || shown === "restarting" || (shown === "unsure" && gone < UNSURE_WAIT_S),
	)
</script>

{#if words}
	<div role="status" class="fixed inset-0 z-50 grid place-items-center bg-background p-6">
		<div class="grid max-w-sm justify-items-center gap-3 text-center">
			{#if waiting}<Spinner class="size-8" />{/if}
			<p class="text-lg font-semibold">{words.title}</p>
			<Muted>{words.text}</Muted>
			{#if shown === "back"}<Button onclick={() => window.location.assign(signInPage())}>Sign in</Button>{/if}
		</div>
	</div>
{:else}
	<ErrorNote error={shutdown.error} />
{/if}
