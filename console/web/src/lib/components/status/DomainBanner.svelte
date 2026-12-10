<!-- On the Status page, only when the domain's certificate needs the owner. -->
<script lang="ts">
	import Notice from "#lib/components/Notice.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { every } from "#lib/state/work.svelte.ts"
	import type { DomainStatus } from "#lib/types.ts"

	const domain = resource<DomainStatus>("/api/v1/domain")
	// The domain has no event: its certificate's renewal is looked at again now and then, as before.
	$effect(() => every(() => domain.refresh(), 60_000))
	const status = $derived(domain.data)
</script>

{#if status?.warn}
	<Notice level="bad" title="The certificate for {status.name} isn't renewing">
		{status.problem ?? "Remote access, on the System page."}
	</Notice>
{/if}
