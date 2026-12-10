<!-- The Logs page: the node's logs and the audit trail, each a view with an address of its own, so back, reload and a
     link keep it. -->
<script lang="ts">
	import PageTitle from "#lib/components/PageTitle.svelte"
	import { buttonVariants } from "#lib/components/ui/button/index.ts"
	import { cn } from "#lib/utils.ts"
	import AuditLog from "./AuditLog.svelte"
	import LogViewer from "./LogViewer.svelte"
	import SupportBundle from "./SupportBundle.svelte"

	type View = "unit" | "audit"

	let { view }: { view: View } = $props()

	const VIEWS: { view: View; href: string; label: string }[] = [
		{ view: "unit", href: "/logs/", label: "The node's logs" },
		{ view: "audit", href: "/audit/", label: "Audit" },
	]
</script>

<PageTitle hint="What the node has written about itself, and who did what on it.">Logs</PageTitle>
<nav aria-label="Which log" class="flex gap-1 rounded-lg border p-1 sm:w-fit">
	{#each VIEWS as each (each.view)}
		<a
			href={each.href}
			aria-current={view === each.view ? "page" : undefined}
			class={cn(buttonVariants({ variant: view === each.view ? "secondary" : "ghost", size: "sm" }), "flex-1 sm:flex-none")}
		>
			{each.label}
		</a>
	{/each}
</nav>
{#if view === "unit"}
	<LogViewer />
	<SupportBundle />
{:else}
	<AuditLog />
{/if}
