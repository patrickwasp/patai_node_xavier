<!-- The link as a QR. uqr comes when a QR is first about to show (loadQr), so where it was awaited the QR is drawn with
     the page; otherwise it fills its box, the same size before and after. -->
<script lang="ts">
	import { loadQr, qrNow, qrPath } from "#lib/twostep.ts"

	let { text }: { text: string } = $props()
	let encoder = $state.raw(qrNow())
	$effect(() => {
		if (encoder) return
		let gone = false
		loadQr()
			.then((loaded) => {
				if (!gone) encoder = loaded
			})
			.catch(() => {})
		return () => {
			gone = true
		}
	})
	const path = $derived(encoder ? qrPath(encoder, text) : null)
</script>

<svg
	viewBox="0 0 {path?.size ?? 1} {path?.size ?? 1}"
	role="img"
	aria-label="QR code for your authenticator app"
	shape-rendering="crispEdges"
	class="size-44 rounded-lg border bg-white"
>
	{#if path}<path fill="#111" d={path.d} />{/if}
</svg>
