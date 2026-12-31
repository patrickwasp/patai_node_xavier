<!-- One of System's rows: a setting and its value now, opening its page. When something on that page needs the owner, the
     row says that instead, in the words Status has for it. -->
<script lang="ts">
	import ListRow from "#lib/components/list/ListRow.svelte"
	import StateText from "#lib/components/list/StateText.svelte"
	import { needAt } from "#lib/state/needs.svelte.ts"

	let { name, href, line, error }: { name: string; href: string; line: string | null; error?: string | null } = $props()
	const need = $derived(needAt(href))
</script>

<ListRow {name} {href}>
	{#snippet sub()}
		{#if need}<StateText level={need.level} text={need.line} />{:else}{line ?? (error ? "Can't be read" : "Not known")}{/if}
	{/snippet}
</ListRow>
