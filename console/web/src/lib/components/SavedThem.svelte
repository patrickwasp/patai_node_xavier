<!-- "I've saved these", and Continue once it's ticked. Until then, leaving the page asks first: the codes go with it. -->
<script lang="ts">
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"

	let {
		ondone,
		class: className = "",
		label = "Continue",
	}: { ondone: () => void | Promise<void>; class?: string; label?: string } = $props()
	let saved = $state(false)
	let leaving = $state(false)

	$effect(() => {
		if (saved) return
		const warn = (event: BeforeUnloadEvent) => event.preventDefault()
		window.addEventListener("beforeunload", warn)
		return () => window.removeEventListener("beforeunload", warn)
	})
</script>

<Label class="items-center gap-3 rounded-lg border bg-card p-3 leading-snug">
	<Checkbox bind:checked={saved} />
	I've saved these
</Label>
<Button
	size="lg"
	class={className}
	disabled={!saved || leaving}
	onclick={async () => {
		leaving = true
		await ondone()
	}}
>
	{label}
</Button>
