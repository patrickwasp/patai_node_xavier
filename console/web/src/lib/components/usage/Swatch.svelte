<!-- A series' colour or hatch, in the chart's legend. The hatches are Patterns with the same id. -->
<script lang="ts">
	import { LOOKS } from "#lib/usage.ts"

	let { look, id }: { look: number; id: string } = $props()
	const style = $derived(LOOKS[look])
</script>

{#if style.fill}
	<span class="size-3 shrink-0 rounded-[3px]" style="background: {style.fill}"></span>
{:else}
	<svg class="size-3 shrink-0" viewBox="0 0 12 12" aria-hidden="true">
		<rect width="12" height="12" rx="3" fill="url(#{id}-p{look})" />
		<rect x=".5" y=".5" width="11" height="11" rx="2.5" fill="none" stroke={style.hatch} />
	</svg>
{/if}
