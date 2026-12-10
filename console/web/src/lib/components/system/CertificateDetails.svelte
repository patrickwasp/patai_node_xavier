<!-- An owner's certificate as the node checked it: where it's used, who issued it, until when, and its fingerprint. -->
<script lang="ts">
	import Row from "#lib/components/Row.svelte"
	import { when } from "#lib/format.ts"
	import type { OwnerCertificate } from "#lib/types.ts"

	let { owner }: { owner: OwnerCertificate } = $props()
</script>

<dl class="grid gap-1.5">
	<Row label="Used at">
		<span class="grid gap-0.5">
			{#each owner.names as name (name)}
				<a href="https://{name}/" class="font-mono break-all underline underline-offset-4">{name}</a>
			{/each}
		</span>
	</Row>
	<Row label="Issued by"><span class="break-all">{owner.issuer}</span></Row>
	<Row label="Valid until">{when(owner.not_after)}</Row>
	<div class="grid gap-1">
		<dt class="text-muted-foreground">Fingerprint</dt>
		<dd><code class="font-mono text-xs break-all select-all">{owner.fingerprint}</code></dd>
	</div>
</dl>
