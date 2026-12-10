<!-- Tailscale's sign-in link, as a link and a QR code for signing in on a phone. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"

	let { url, onagain }: { url: string; onagain: () => void } = $props()
	// undefined while uqr loads, null if it couldn't draw one.
	let qr = $state<string | null | undefined>(undefined)
	$effect(() => {
		const link = url
		let current = true
		import("uqr")
			.then(({ renderSVG }) => {
				if (current) qr = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(renderSVG(link, { border: 1, ecc: "M" }))}`
			})
			.catch(() => {
				if (current) qr = null
			})
		return () => {
			current = false
		}
	})
</script>

<div class="grid gap-3">
	<Muted>Open this on a device signed in to your Tailscale account.</Muted>
	<div class="flex flex-wrap items-center gap-4">
		{#if qr}
			<img src={qr} alt="QR code of the sign-in link" width={176} height={176} class="rounded-md border" />
		{:else if qr === undefined}
			<!-- Its place, kept while it's drawn, so nothing moves when it comes. -->
			<span aria-hidden="true" class="block size-[176px]"></span>
		{/if}
		<div class="grid gap-2">
			<a href={url} target="_blank" rel="noreferrer" class="break-all underline underline-offset-4">{url}</a>
			<div><Button variant="outline" size="sm" onclick={onagain}>Use an auth key instead</Button></div>
		</div>
	</div>
</div>
