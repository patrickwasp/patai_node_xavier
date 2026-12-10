<!-- One setting's control: a checkbox, a list of its choices, or a number. -->
<script lang="ts">
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Input } from "#lib/components/ui/input/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { optionWords, settingOptions } from "#lib/apps.ts"
	import type { SettingValue, WorkloadSetting } from "#lib/types.ts"

	let {
		setting,
		value,
		limit,
		disabled,
		onchange,
	}: {
		setting: WorkloadSetting
		value: SettingValue
		limit?: number
		disabled: boolean
		onchange: (value: SettingValue) => void
	} = $props()

	const id = $props.id()
	// What's set stays in the list even over this model's limit, marked, so the list never shows another value.
	const options = $derived(settingOptions(setting, value, limit))
	const high = $derived(limit ?? setting.max)
</script>

{#snippet label()}<Label for={id} class="font-medium">{setting.title}</Label>{/snippet}

{#if setting.type === "bool"}
	<Label class="font-medium">
		<Checkbox bind:checked={() => value === true, (checked) => onchange(checked === true)} {disabled} />
		{setting.title}
	</Label>
{:else if options}
	<div class="grid gap-1.5">
		{@render label()}
		<select
			{id}
			value={String(value)}
			{disabled}
			onchange={(event) => {
				const picked = options.find((option) => String(option.value) === event.currentTarget.value)
				onchange(picked === undefined ? null : picked.value)
			}}
			class="h-8 w-full min-w-0 rounded-lg border border-input bg-transparent px-2 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 dark:bg-input/30"
		>
			{#each options as option (String(option.value))}
				<option value={String(option.value)}>{optionWords(setting, option)}</option>
			{/each}
		</select>
	</div>
{:else}
	<div class="grid gap-1.5">
		{@render label()}
		<Input
			{id}
			type="number"
			inputmode="decimal"
			min={setting.min}
			max={high}
			step={setting.type === "int" ? 1 : 0.01}
			value={value === null ? "" : String(value)}
			placeholder="Model's"
			{disabled}
			oninput={(event) => {
				const text = event.currentTarget.value.trim()
				onchange(text === "" ? null : Number(text))
			}}
		/>
	</div>
{/if}
