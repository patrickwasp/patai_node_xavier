<!-- An install under way: how far it has got, and what it's doing. -->
<script lang="ts">
	import Muted from "#lib/components/Muted.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import ProgressBar from "#lib/components/ProgressBar.svelte"
	import type { Updates } from "#lib/types.ts"

	let { updates }: { updates: Updates } = $props()
	const version = $derived(updates.history[0]?.version)
</script>

<Panel title={version ? `Installing ${version}` : "Installing an update"}>
	<ProgressBar percent={updates.percent} label="How far the install has got" />
	{#if updates.step}<Muted>{updates.step.replace(/\.+$/, "")}</Muted>{/if}
</Panel>
