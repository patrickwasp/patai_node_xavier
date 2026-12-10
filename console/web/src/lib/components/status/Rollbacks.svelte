<!-- Releases this node tried and went back from, each with why. Wide spans both columns of a page's grid. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import { when } from "#lib/format.ts"
	import type { Report } from "#lib/report.ts"

	let { report, wide = false }: { report: Report; wide?: boolean } = $props()
</script>

{#if report.rollbacks.length > 0}
	<Panel title="Updates that didn't work" class={wide ? "md:col-span-2" : ""}>
		<Muted>The node went back to the release it had before.</Muted>
		<ul class="grid gap-3">
			{#each report.rollbacks as rollback, index (index)}
				<li class="grid gap-0.5">
					<p class="font-medium">
						{rollback.version ?? "An update"}{#if rollback.time}<span class="font-normal text-muted-foreground">
								· {when(rollback.time)}</span
							>{/if}
					</p>
					<p class="font-mono text-xs">{rollback.reason ?? "No reason was recorded."}</p>
				</li>
			{/each}
		</ul>
	</Panel>
{/if}
