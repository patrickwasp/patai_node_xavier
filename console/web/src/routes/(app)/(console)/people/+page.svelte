<!-- The node's people, for an owner. -->
<script lang="ts">
	import PageTitle from "#lib/components/PageTitle.svelte"
	import PeoplePanel from "#lib/components/people/PeoplePanel.svelte"
	import { title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title("People")}</title></svelte:head>

<PageTitle>People</PageTitle>
<PeoplePanel />
