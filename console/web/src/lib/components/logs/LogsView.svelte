<!-- The Logs page: the node's logs, who did what on it, and its jobs, each a view with an address of its own, so back,
     reload and a link keep it. -->
<script lang="ts">
	import PageHead from "#lib/components/PageHead.svelte"
	import Segmented from "#lib/components/list/Segmented.svelte"
	import AuditLog from "./AuditLog.svelte"
	import JobList from "./JobList.svelte"
	import LogViewer from "./LogViewer.svelte"
	import SupportBundle from "./SupportBundle.svelte"

	const VIEWS = { "/logs/": "Node", "/audit/": "Audit", "/jobs/": "Jobs" }
	type View = keyof typeof VIEWS

	let { view }: { view: View } = $props()
</script>

<PageHead title="Logs" tab={view === "/logs/" ? "Logs" : VIEWS[view]}>
	{#snippet action()}<Segmented label="Which log" value={view} options={Object.entries(VIEWS) as [View, string][]} href={(to) => to} />{/snippet}
</PageHead>
{#if view === "/logs/"}
	<LogViewer />
	<SupportBundle />
{:else if view === "/audit/"}
	<AuditLog />
{:else}
	<JobList />
{/if}
