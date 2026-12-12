<script lang="ts">
	import Check from "@lucide/svelte/icons/check"
	import Copy from "@lucide/svelte/icons/copy"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { copyText } from "#lib/browser.ts"

	let { text, label = "Copy", compact = false }: { text: string; label?: string; compact?: boolean } = $props()
	let result = $state<"idle" | "copied" | "failed">("idle")

	async function copy() {
		result = (await copyText(text)) ? "copied" : "failed"
		setTimeout(() => (result = "idle"), 2500)
	}
</script>

{#if compact}
	<!-- Just the icon, beside what it copies, at least 44 px square. -->
	<Button type="button" variant="outline" size="icon" class="size-11 shrink-0" onclick={copy} aria-label={result === "copied" ? "Copied" : label}>
		{#if result === "copied"}<Check aria-hidden="true" />{:else}<Copy aria-hidden="true" />{/if}
	</Button>
{:else}
	<Button type="button" variant="outline" onclick={copy}>
		{#if result === "copied"}<Check aria-hidden="true" />{:else}<Copy aria-hidden="true" />{/if}
		{result === "copied" ? "Copied" : result === "failed" ? "Couldn't copy: select it yourself" : label}
	</Button>
{/if}
