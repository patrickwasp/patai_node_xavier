<!-- A key's limits, as fields of its form: the APIs it can use, and how much. -->
<script lang="ts">
	import Field from "#lib/components/Field.svelte"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { MB } from "#lib/apps.ts"
	import type { App, KeyLimits } from "#lib/types.ts"

	let { app, limits }: { app: App; limits?: KeyLimits } = $props()

	const allowed = (name: string) => !limits || limits.apis.length === 0 || limits.apis.includes(name)
	const shown = (value: number | undefined, scale = 1) => (value ? String(Math.round((value / scale) * 10) / 10) : "")
</script>

<fieldset class="grid gap-1.5">
	<legend class="mb-1.5 text-sm font-medium">APIs it can use</legend>
	{#each app.apis as item (item.name)}
		<Label class="font-normal"><Checkbox name="api-{item.name}" checked={allowed(item.name)} />{item.title}</Label>
	{/each}
</fieldset>
<div class="grid grid-cols-2 gap-3">
	<Field
		label="Requests at once"
		name="max_concurrent"
		type="number"
		min={0}
		max={64}
		step={1}
		value={shown(limits?.max_concurrent)}
		placeholder="No limit"
	/>
	<Field
		label="Largest request (MB)"
		name="max_body"
		type="number"
		min={0}
		max={64}
		step={0.1}
		value={shown(limits?.max_body, MB)}
		placeholder="No limit"
	/>
	<Field
		label="Tokens a day"
		name="tokens_per_day"
		type="number"
		min={0}
		step={1}
		value={shown(limits?.tokens_per_day)}
		placeholder="No limit"
	/>
	<Field
		label="Images a day"
		name="images_per_day"
		type="number"
		min={0}
		step={1}
		value={shown(limits?.images_per_day)}
		placeholder="No limit"
	/>
</div>
<p class="text-xs text-muted-foreground">Empty is no limit. A day starts at midnight UTC.</p>
