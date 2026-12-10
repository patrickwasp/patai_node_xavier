<!-- Who and what else can manage the node: API tokens and SSH keys. People are on the People page, and each person's
     password on their Account (patai_docs notes/people.md, 1). -->
<script lang="ts">
	import SshKeys from "#lib/components/access/SshKeys.svelte"
	import Tokens from "#lib/components/access/Tokens.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import { title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title("Access")}</title></svelte:head>

<PageTitle>Access</PageTitle>
<Tokens />
<SshKeys />
