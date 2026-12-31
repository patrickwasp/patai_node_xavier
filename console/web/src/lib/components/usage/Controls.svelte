<!-- A usage page's period, and which models when there are outside ones. -->
<script lang="ts">
	import { PERIODS, type View } from "#lib/usage.ts"
	import Segmented from "#lib/components/list/Segmented.svelte"

	let { view, change, outside }: { view: View; change: (next: Partial<View>) => void; outside: boolean } = $props()
</script>

<div class="flex flex-wrap gap-2">
	<Segmented label="Period" fill="phone" value={view.period} onchange={(period) => change({ period })} options={PERIODS} />
	{#if outside}
		<Segmented
			label="Models"
			value={view.where}
			onchange={(where) => change({ where })}
			options={[
				["all", "All models"],
				["node", "Local"],
				["outside", "Outside"],
			]}
		/>
	{/if}
</div>
