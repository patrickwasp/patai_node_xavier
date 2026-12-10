<script lang="ts">
	import type { Snippet } from "svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { Submit } from "#lib/state/work.svelte.ts"
	import ErrorNote from "./ErrorNote.svelte"

	let {
		title,
		description,
		submit,
		destructive,
		action,
		children,
	}: {
		title: string
		description?: string | Snippet
		submit: string
		destructive: boolean
		action: (form: FormData) => Promise<void>
		children?: Snippet
	} = $props()
	const form = new Submit((data) => action(data))
</script>

<form onsubmit={form.onsubmit} class="grid gap-4">
	<Dialog.Header>
		<Dialog.Title>{title}</Dialog.Title>
		{#if description}
			<Dialog.Description>
				{#if typeof description === "string"}{description}{:else}{@render description()}{/if}
			</Dialog.Description>
		{/if}
	</Dialog.Header>
	{@render children?.()}
	<ErrorNote error={form.error} />
	<Dialog.Footer>
		<Dialog.Close>
			{#snippet child({ props })}<Button {...props} type="button" variant="outline">Cancel</Button>{/snippet}
		</Dialog.Close>
		<Button type="submit" variant={destructive ? "destructive" : "default"} disabled={form.busy}>
			{form.busy ? "Working…" : submit}
		</Button>
	</Dialog.Footer>
</form>
