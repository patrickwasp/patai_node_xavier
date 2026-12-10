<!-- Account › Two-step sign-in (components/twostep/TwoStepPage.svelte). -->
<script lang="ts">
	import BackLink from "#lib/components/BackLink.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import TwoStepPage from "#lib/components/twostep/TwoStepPage.svelte"
	import { isOwner, session, title } from "#lib/state/node.svelte.ts"

	const me = session()
</script>

<svelte:head><title>{title("Two-step sign-in")}</title></svelte:head>
<BackLink href="/account/" class="-mb-3">Account</BackLink>
<PageTitle hint="A code or a passkey, as well as your password.">Two-step sign-in</PageTitle>
<TwoStepPage owner={isOwner(me.data)} />
