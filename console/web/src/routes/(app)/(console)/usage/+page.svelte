<!-- AI use on the node, for an owner: apps, people and models, each opening a page of its own. -->
<script lang="ts">
	import PageHead from "#lib/components/PageHead.svelte"
	import UsageOverview from "#lib/components/usage/UsageOverview.svelte"
	import { session } from "#lib/state/node.svelte.ts"
</script>

<PageHead title="Usage" />
<UsageOverview me={session().data?.id ?? ""} />
