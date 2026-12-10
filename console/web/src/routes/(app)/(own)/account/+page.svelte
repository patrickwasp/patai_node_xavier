<!-- A person's own Account: everyone's. -->
<script lang="ts">
	import PageTitle from "#lib/components/PageTitle.svelte"
	import Account from "#lib/components/people/Account.svelte"
	import { title } from "#lib/state/node.svelte.ts"
</script>

<svelte:head><title>{title("Account")}</title></svelte:head>

<PageTitle>Account</PageTitle>
<Account />
