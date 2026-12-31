<!-- The node's people, for an owner. -->
<script lang="ts">
	import PageHead from "#lib/components/PageHead.svelte"
	import PeopleList from "#lib/components/people/PeopleList.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"

	let adding = $state(false)
</script>

<PageHead title="People">
	{#snippet action()}<Button onclick={() => (adding = true)}>Add a person</Button>{/snippet}
</PageHead>
<PeopleList bind:adding />
