<!-- Tokens by day or month as stacked bars, drawn at the width they have; the bucket under the pointer, or chosen with
     the arrow keys, is the one in focus. -->
<script lang="ts">
	import { compact, LOOKS, type ChartData } from "#lib/usage.ts"
	import Patterns from "./Patterns.svelte"

	let {
		data,
		focus,
		onfocus,
		label,
	}: { data: ChartData; focus: number; onfocus: (i: number) => void; label: string } = $props()

	const uid = $props.id()
	const id = uid.replace(/[^a-zA-Z0-9]/g, "")
	let holder = $state<HTMLDivElement>()
	let width = $state(0)
	// Measured before it's painted, so it's drawn at its width the first time.
	$effect(() => {
		const el = holder
		if (!el) return
		width = el.clientWidth
		const watch = new ResizeObserver(() => (width = el.clientWidth))
		watch.observe(el)
		return () => watch.disconnect()
	})

	const H = 176
	const L = 44
	const B = 22
	const T = 10
	const R = 4
	const W = $derived(Math.max(200, width - 8))
	const n = $derived(data.buckets.length)
	const top = $derived.by(() => {
		const raw = Math.max(1, ...data.values.map((v) => v.reduce((a, x) => a + x, 0)))
		const p = Math.pow(10, Math.floor(Math.log10(raw)))
		return [1, 2, 2.5, 5, 10].map((s) => s * p).find((t) => t >= raw) ?? raw
	})
	const y = (v: number) => T + (H - T - B) * (1 - v / top)
	const cw = $derived((W - L - R) / n)
	const bw = $derived(Math.max(2, Math.min(28, cw * 0.66)))

	type Shape = { key: string; d: string | null; x: number; y: number; h: number; fill: string; stroke?: string }
	const shapes = $derived.by(() => {
		const out: Shape[] = []
		data.values.forEach((values, i) => {
			const bx = L + i * cw + (cw - bw) / 2
			let base = y(0)
			const live = values.map((v, s) => [v, s] as const).filter(([v]) => v > 0)
			live.forEach(([v, s], j) => {
				const h = Math.max(1, y(0) - y(v))
				const gap = j > 0 ? 2 : 0
				const yy = base - h
				const hh = Math.max(0.5, h - gap)
				base = yy
				const look = LOOKS[data.series[s].look]
				const r = j === live.length - 1 ? Math.min(3, bw / 2, hh) : 0
				out.push({
					key: `b${i}-${s}`,
					d: r ? `M${bx} ${yy + hh}V${yy + r}q0 -${r} ${r} -${r}h${bw - 2 * r}q${r} 0 ${r} ${r}V${yy + hh}Z` : null,
					x: bx,
					y: yy,
					h: hh,
					fill: look.fill ?? `url(#${id}-p${data.series[s].look})`,
					stroke: look.hatch,
				})
			})
		})
		return out
	})

	type Anchor = "start" | "middle" | "end"
	const xLabels = $derived.by((): [number, Anchor][] => {
		if (n === 12) return [0, 3, 6, 9, 11].map((i) => [i, i === 0 ? "start" : i === 11 ? "end" : "middle"])
		if (n <= 7) return data.buckets.map((_, i) => [i, "middle"])
		return [
			[0, "start"],
			[Math.floor(n / 2), "middle"],
			[n - 1, "end"],
		]
	})

	function at(event: PointerEvent & { currentTarget: SVGSVGElement }): number {
		const r = event.currentTarget.getBoundingClientRect()
		return Math.max(0, Math.min(n - 1, Math.floor(((event.clientX - r.left) * (W / r.width) - L) / cw)))
	}
	function key(event: KeyboardEvent) {
		if (event.key === "ArrowLeft") onfocus(Math.max(0, focus - 1))
		if (event.key === "ArrowRight") onfocus(Math.min(n - 1, focus + 1))
	}
</script>

<div bind:this={holder} class="pr-2" style="height: {H}px; touch-action: pan-y">
	{#if width > 0}
		<!-- A picture of the numbers that the arrow keys move through, as the old console's was: the table view has them
		     as text. -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
		<svg
			viewBox="0 0 {W} {H}"
			preserveAspectRatio="none"
			tabindex="0"
			role="img"
			aria-label={label}
			class="block size-full overflow-visible rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring [&_text]:fill-muted-foreground [&_text]:text-[11px] [&_text]:tabular-nums"
			onpointermove={(event) => onfocus(at(event))}
			onpointerdown={(event) => onfocus(at(event))}
			onkeydown={key}
		>
			<Patterns {id} />
			{#each [0, top / 2, top] as t (t)}
				<g>
					<line x1={L} x2={W - R} y1={y(t)} y2={y(t)} stroke={t ? "var(--border)" : "var(--rule)"} />
					<text x={L - 6} y={y(t) + 4} text-anchor="end">{t ? compact(t) : "0"}</text>
				</g>
			{/each}
			{#each data.buckets as _, i (i)}
				<rect x={L + i * cw} y={T} width={cw} height={H - T - B} fill={i === focus ? "var(--muted)" : "transparent"} />
			{/each}
			{#each shapes as s (s.key)}
				{#if s.d}
					<path
						d={s.d}
						fill={s.fill}
						pointer-events="none"
						stroke={s.stroke}
						stroke-width={s.stroke ? 1 : undefined}
					/>
				{:else}
					<rect
						x={s.x}
						y={s.y}
						width={bw}
						height={s.h}
						fill={s.fill}
						pointer-events="none"
						stroke={s.stroke}
						stroke-width={s.stroke ? 1 : undefined}
					/>
				{/if}
			{/each}
			{#each xLabels as [i, anchor] (i)}
				<text
					x={(L + (i + 0.5) * cw + (anchor === "start" ? -cw / 2 : anchor === "end" ? cw / 2 : 0)).toFixed(1)}
					y={H - 6}
					text-anchor={anchor}>{data.buckets[i].label}</text
				>
			{/each}
		</svg>
	{/if}
</div>
