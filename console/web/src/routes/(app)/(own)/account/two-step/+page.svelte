<!-- Account › Two-step sign-in (components/twostep/TwoStepPage.svelte). -->
<script lang="ts">
	import PageHead from "#lib/components/PageHead.svelte"
	import TwoStepPage from "#lib/components/twostep/TwoStepPage.svelte"
	import { isOwner, session } from "#lib/state/node.svelte.ts"

	const me = session()
</script>

<PageHead title="Two-step sign-in" />
<TwoStepPage owner={isOwner(me.data)} />
