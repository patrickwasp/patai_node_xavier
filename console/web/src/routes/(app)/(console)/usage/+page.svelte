<!-- AI use on the node, for an owner: apps, people and models, each opening a page of its own. -->
<script lang="ts">
	import PageTitle from "#lib/components/PageTitle.svelte"
	import UsageOverview from "#lib/components/usage/UsageOverview.svelte"
	import { session, title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title("Usage")}</title></svelte:head>

<PageTitle>Usage</PageTitle>
<UsageOverview me={session().data?.id ?? ""} />
