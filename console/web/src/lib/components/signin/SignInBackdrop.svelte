<!-- Behind the sign-in form: flat rings that fade up and down (lib/pond.ts). It's loaded after the form is up and fades
     in over it, so signing in never waits for it, and the page is plain where WebGL isn't there. A still frame with
     motion reduced. `sent` counts the presses of Sign in, each brightening the rings for a moment. -->
<script lang="ts">
	import { untrack } from "svelte"
	import { MediaQuery } from "svelte/reactivity"
	import type { Pond } from "#lib/pond.ts"
	import { cn } from "#lib/utils.ts"

	let { sent }: { sent: number } = $props()
	const reduced = new MediaQuery("(prefers-reduced-motion: reduce)")
	let canvas = $state<HTMLCanvasElement>()
	let pond: Pond | null = null
	let shown = $state(false)

	$effect(() => {
		let gone = false
		import("#lib/pond.ts")
			.then(({ pond: start }) => {
				if (gone || !canvas) return
				pond = start(canvas, untrack(() => reduced.current))
				if (pond) shown = true
			})
			.catch(() => {})
		return () => {
			gone = true
			pond?.stop()
			pond = null
		}
	})

	$effect(() => {
		const still = reduced.current
		pond?.still(still)
	})

	$effect(() => {
		if (sent > 0) untrack(() => pond?.sent())
	})
</script>

<canvas
	bind:this={canvas}
	aria-hidden="true"
	class={cn(
		"pointer-events-none fixed inset-0 -z-10 size-full opacity-0 transition-opacity duration-700 ease-[cubic-bezier(0.2,0.7,0.1,1)] motion-reduce:transition-none",
		shown && "opacity-100",
	)}
></canvas>
