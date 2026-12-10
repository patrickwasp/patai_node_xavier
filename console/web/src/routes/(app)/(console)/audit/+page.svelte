<!-- The audit trail: a view of the Logs page, at an address of its own. -->
<script lang="ts">
	import LogsView from "#lib/components/logs/LogsView.svelte"
	import { title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title("Audit")}</title></svelte:head>

<LogsView view="audit" />
