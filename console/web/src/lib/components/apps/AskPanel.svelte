<!-- An app's ask for one of a service's models, such as Chat's for patbot, while it holds (docs/apps.md, Asked by an
     app). Choosing a model by hand ends it. -->
<script lang="ts">
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { when } from "#lib/format.ts"
	import type { ModelAsk, WorkloadStack } from "#lib/types.ts"

	let { stack, ask }: { stack: WorkloadStack; ask: ModelAsk } = $props()
	const title = $derived(stack.models.find((model) => model.name === ask.model)?.title || ask.model)
</script>

<Panel id="asked" title="Asked by {ask.app_title || ask.app}">
	<dl class="grid gap-1.5">
		<Row label="Model">{title}</Row>
		{#if ask.for}<Row label="For">{ask.for}</Row>{/if}
		<Row label="Until">{when(ask.until)}</Row>
		<Row label="Now">{ask.state === "on" ? "Running" : "Changing once nothing is being answered"}</Row>
	</dl>
</Panel>
