<!-- The hatches the chart's third and fourth series are drawn in, by id, for the bars and their swatches. -->
<svelte:options namespace="svg" />

<script lang="ts">
	import { LOOKS } from "#lib/usage.ts"

	let { id }: { id: string } = $props()
</script>

<defs>
	{#each LOOKS as look, i (i)}
		{#if look.hatch}
			<pattern
				id="{id}-p{i}"
				width="5"
				height="5"
				patternUnits="userSpaceOnUse"
				patternTransform="rotate({look.angle})"
			>
				<rect width="5" height="5" fill="var(--card)" />
				<rect width="2" height="5" fill={look.hatch} />
			</pattern>
		{/if}
	{/each}
</defs>
