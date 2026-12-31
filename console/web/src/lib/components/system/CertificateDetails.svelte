<!-- An owner's certificate as the node checked it, as a List's rows: where it's used, who issued it, until when, and its
     fingerprint. -->
<script lang="ts">
	import Fact from "#lib/components/list/Fact.svelte"
	import { when } from "#lib/format.ts"
	import type { OwnerCertificate } from "#lib/types.ts"

	let { owner }: { owner: OwnerCertificate } = $props()
</script>

<Fact label="Used at" mono>
	<span class="grid gap-0.5">
		{#each owner.names as name (name)}<a href="https://{name}/" class="underline underline-offset-4">{name}</a>{/each}
	</span>
</Fact>
{#if (owner.unused ?? []).length > 0}<Fact label="Not used at" value={owner.unused.join(" ")} mono />{/if}
<Fact label="Issued by" value={owner.issuer} />
<Fact label="Until" value={when(owner.not_after)} />
<Fact label="Fingerprint" value={owner.fingerprint} mono />
