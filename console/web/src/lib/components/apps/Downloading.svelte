<!-- A download under way: how much has arrived, or the step after it. -->
<script lang="ts">
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { bytes } from "#lib/format.ts"
	import type { WorkloadFetch } from "#lib/types.ts"

	let { fetch }: { fetch: WorkloadFetch } = $props()
	const what = $derived(fetch.step === "model" ? "the model" : "its software")
	const percent = $derived(fetch.total > 0 ? Math.round((fetch.done / fetch.total) * 100) : 0)
</script>

{#if fetch.step === "checking" || fetch.step === "loading"}
	<div role="status" class="flex items-center gap-2 text-sm">
		<Spinner class="size-4" />{fetch.step === "checking" ? "Checking it" : "Unpacking its software"}
	</div>
{:else}
	<div class="grid gap-1.5">
		{#if fetch.total > 0}<ProgressBar {percent} label="How much of {what} has arrived" />{/if}
		<p class="text-sm text-muted-foreground">
			Downloading {what} from {fetch.source}: {bytes(fetch.done)}{fetch.total > 0 ? ` of ${bytes(fetch.total)}` : " so far"}
		</p>
	</div>
{/if}
