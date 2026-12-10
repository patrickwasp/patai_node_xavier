<!-- On the Status page, only when the domain's certificate needs the owner. -->
<script lang="ts">
	import Notice from "#lib/components/Notice.svelte"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { DomainStatus } from "#lib/types.ts"

	const domain = resource<DomainStatus>("/api/v1/domain")
	const status = $derived(domain.data)
</script>

{#if status?.warn}
	<Notice level="bad" title="The certificate for {status.name} isn't renewing">
		{status.problem ?? "Remote access, on the System page."}
	</Notice>
{/if}
