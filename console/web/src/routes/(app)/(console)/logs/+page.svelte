<!-- The node's logs: a view of the Logs page, with the audit trail at /audit/. -->
<script lang="ts">
	import LogsView from "#lib/components/logs/LogsView.svelte"
	import { title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title("Logs")}</title></svelte:head>

<LogsView view="unit" />
