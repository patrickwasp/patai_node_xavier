<!-- An app's ask for one of a service's models, such as Chat's for patbot, while it holds (docs/apps.md, Asked by an
     app). Choosing a model by hand ends it. -->
<script lang="ts">
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import { when } from "#lib/format.ts"
	import type { ModelAsk, WorkloadStack } from "#lib/types.ts"

	let { stack, ask }: { stack: WorkloadStack; ask: ModelAsk } = $props()
	const title = $derived(stack.models.find((model) => model.name === ask.model)?.title || ask.model)
</script>

<Section id="asked" title="Asked by {ask.app_title || ask.app}">
	<List>
		<ListRow
			name={title}
			sub={[ask.state === "on" ? "Running" : "Changing once nothing is being answered", ask.for, `Until ${when(ask.until)}`]
				.filter(Boolean)
				.join(" · ")}
		/>
	</List>
</Section>
