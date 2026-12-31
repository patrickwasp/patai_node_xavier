<!-- The certificate's fingerprint, which wraps between its pairs. -->
<script lang="ts">
	let { value }: { value: string } = $props()
</script>

<code class="font-mono text-sm">{#each value.split(":") as pair, i (i)}{#if i > 0}:<wbr />{/if}{pair}{/each}</code>
