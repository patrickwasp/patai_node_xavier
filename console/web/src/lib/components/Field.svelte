<script lang="ts">
	import type { HTMLInputAttributes, HTMLInputTypeAttribute } from "svelte/elements"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"

	let {
		label,
		hint,
		id,
		value = $bindable(),
		...input
	}: { label: string; hint?: string; type?: Exclude<HTMLInputTypeAttribute, "file"> } & Omit<HTMLInputAttributes, "type" | "files"> =
		$props()
	const generated = $props.id()
	const inputId = $derived(id ?? generated)
</script>

<div class="grid gap-1.5">
	<Label for={inputId}>{label}</Label>
	<Input id={inputId} aria-describedby={hint ? `${inputId}-hint` : undefined} bind:value {...input} />
	{#if hint}<p id="{inputId}-hint" class="text-xs text-muted-foreground">{hint}</p>{/if}
</div>
