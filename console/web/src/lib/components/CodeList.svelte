<!-- Recovery codes, which the node shows once: one to a line so none breaks in the middle, and ways to keep them. -->
<script lang="ts">
	import Download from "@lucide/svelte/icons/download"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { downloadText } from "#lib/browser.ts"
	import CopyButton from "./CopyButton.svelte"

	let { codes, name }: { codes: string[]; name: string } = $props()
	const plain = $derived(codes.join("\n"))
	const file = $derived(
		[
			`Recovery codes for ${name}`,
			"",
			"Each code works once, in place of your password or a two-step code.",
			"Keep them somewhere safe. The node can't show them again.",
			"",
			plain,
			"",
		].join("\n"),
	)
</script>

<div class="grid gap-4">
	<ol class="grid gap-y-1 font-mono text-sm whitespace-nowrap select-all">
		{#each codes as code (code)}<li>{code}</li>{/each}
	</ol>
	<div class="grid grid-cols-[repeat(auto-fit,minmax(11rem,1fr))] gap-2">
		<CopyButton text={plain} label="Copy codes" />
		<Button type="button" variant="outline" onclick={() => downloadText(`${name}-recovery-codes.txt`, file)}>
			<Download aria-hidden="true" />
			Download as a file
		</Button>
	</div>
</div>
