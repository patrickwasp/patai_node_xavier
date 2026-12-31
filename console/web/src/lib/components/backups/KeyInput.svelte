<!-- A backup key pasted, or read from its file. -->
<script lang="ts">
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { Textarea } from "#lib/components/ui/textarea/index.ts"

	let { label = "Backup key", value = $bindable("") }: { label?: string; value?: string } = $props()
	let file = $state<HTMLInputElement>()

	async function read(event: Event & { currentTarget: HTMLInputElement }) {
		const input = event.currentTarget
		const chosen = input.files?.[0]
		if (chosen && chosen.size < 64 * 1024) value = await chosen.text()
		input.value = ""
	}
</script>

<div class="grid gap-1.5">
	<Label for="backup-key">{label}</Label>
	<Textarea
		id="backup-key"
		name="secret"
		bind:value
		rows={3}
		autocomplete="off"
		spellcheck={false}
		placeholder="AGE-SECRET-KEY-PQ-1…"
		class="font-mono"
		required
	/>
	<input bind:this={file} type="file" accept=".txt,text/plain" class="hidden" onchange={read} />
	<Button type="button" size="sm" variant="ghost" class="justify-self-start" onclick={() => file?.click()}>
		Choose its file
	</Button>
</div>
