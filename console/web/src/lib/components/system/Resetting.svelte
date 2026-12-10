<!-- Over the whole page once a factory reset has started: the claim code for the next owner, shown this once. -->
<script lang="ts">
	import CopyButton from "#lib/components/CopyButton.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import Notice from "#lib/components/Notice.svelte"

	let { code }: { code: string } = $props()
</script>

<div role="status" class="fixed inset-0 z-50 grid place-items-center overflow-y-auto bg-background p-6">
	<div class="grid w-full max-w-md gap-4">
		<div class="grid gap-1">
			<p class="text-lg font-semibold">The node is resetting</p>
			<Muted>
				It comes back in a couple of minutes with no owner, its factory name and a new certificate, so this page won't
				reconnect. Its screen shows its address and fingerprint.
			</Muted>
		</div>
		<Notice level="warn" title="Claim code for the next owner">
			<p>The node's screen shows it too. Nothing else will show it to you again.</p>
			<code class="mt-2 block font-mono text-sm break-all select-all">{code}</code>
		</Notice>
		<CopyButton text={code} label="Copy code" />
	</div>
</div>
