<!-- A patai://connect link as a QR, with when it runs out. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import type { Code } from "#lib/types.ts"

	let { code, label }: { code: Code; label: string } = $props()

	/** Whole seconds until a code runs out, by this browser's clock. */
	const secondsLeft = (expiresAt: string, now: number) =>
		Math.max(0, Math.round((new Date(expiresAt).getTime() - now) / 1000))

	// The code's modules as one path, a run of dark ones in a row to each piece, with a module of light round them.
	let qr = $state<{ size: number; path: string } | null>(null)
	$effect(() => {
		const url = code.url
		let current = true
		import("uqr")
			.then(({ encode }) => {
				if (!current) return
				const { size, data } = encode(url, { ecc: "M", border: 1 })
				let path = ""
				data.forEach((row, y) => {
					for (let x = 0; x < row.length; x++) {
						if (!row[x]) continue
						let run = 1
						while (row[x + run]) run++
						path += `M${x} ${y}h${run}v1h-${run}z`
						x += run - 1
					}
				})
				qr = { size, path }
			})
			.catch(() => {
				if (current) qr = null
			})
		return () => {
			current = false
		}
	})

	// The time, not what's left: a new code counts from its own expiry at once, never from the last one's 0.
	let now = $state(Date.now())
	$effect(() => {
		const timer = setInterval(() => (now = Date.now()), 1000)
		return () => clearInterval(timer)
	})
	const left = $derived(secondsLeft(code.expires_at, now))
</script>

{#if left === 0}
	<Muted>Expired.</Muted>
{:else}
	<div class="grid justify-items-center gap-2">
		{#if qr}
			<svg
				role="img"
				aria-label={label}
				width="224"
				height="224"
				viewBox="0 0 {qr.size} {qr.size}"
				shape-rendering="crispEdges"
				class="rounded-md border bg-white"
			>
				<path d={qr.path} fill="#000" />
			</svg>
		{:else}
			<Spinner />
		{/if}
		<Muted>Scan with patai. {Math.floor(left / 60)}:{String(left % 60).padStart(2, "0")} left.</Muted>
	</div>
{/if}
