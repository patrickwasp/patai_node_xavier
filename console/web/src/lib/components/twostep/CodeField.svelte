<!-- A six-digit code, as authenticator apps show it. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"

	let { name = "code", label = "Code", invalid = false }: { name?: string; label?: string; invalid?: boolean } = $props()
</script>

<Field
	{label}
	{name}
	inputmode="numeric"
	autocomplete="one-time-code"
	placeholder="000000"
	maxlength={7}
	pattern={"[0-9 ]{6,7}"}
	required
	aria-invalid={invalid || undefined}
	class="h-12 text-center font-mono text-xl font-medium tracking-[0.3em]"
/>
