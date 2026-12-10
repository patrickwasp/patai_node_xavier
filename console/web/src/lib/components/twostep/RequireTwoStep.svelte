<!-- People's Two-step sign-in: whom owners require it of. An owner sets up their own first. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { api } from "#lib/state/api.ts"
	import { field } from "#lib/state/work.svelte.ts"
	import type { Required } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"
	import Group from "./Group.svelte"
	import Line from "./Line.svelte"

	let { required, mine, onchanged }: { required: Required; mine: boolean; onchanged: () => Promise<void> } = $props()

	const REQUIRED: Record<Required, string> = { off: "Off", owners: "Owners", everyone: "Everyone" }
	let open = $state(false)
	// What the dialog starts on, each time it opens.
	let choice = $state<string>("everyone")
	function change() {
		choice = required === "off" ? "everyone" : required
		open = true
	}
</script>

<Group title="Two-step sign-in">
	<Line title="Required for" sub={mine ? undefined : "Set up your own first."}>
		{#snippet action()}
			<span class="flex items-center gap-3">
				<span class="text-muted-foreground">{REQUIRED[required]}</span>
				{#if mine}
					<Button size="sm" variant="outline" onclick={change}>Change</Button>
				{:else}
					<a
						href="/account/two-step/"
						class={cn("inline-flex h-8 items-center rounded-lg bg-primary px-3 text-sm font-medium text-primary-foreground")}
					>
						Set up
					</a>
				{/if}
			</span>
		{/snippet}
	</Line>
	<FormDialog
		bind:open
		title="Require two-step sign-in"
		description="Anyone who needs it and hasn't set it up does so at their next page."
		submit="Save"
		action={async (form) => {
			await api("/api/v1/two-step", {
				method: "PUT",
				body: { required: field(form, "required"), current_password: field(form, "current_password") },
			})
			open = false
			await onchanged()
		}}
	>
		<Choice
			name="required"
			label="Required for"
			bind:value={choice}
			options={[
				{ value: "off", label: "Off", hint: "Each person chooses." },
				{ value: "owners", label: "Owners", hint: "Every owner needs it." },
				{ value: "everyone", label: "Everyone", hint: "Owners and members." },
			]}
		/>
		<CurrentPassword />
	</FormDialog>
</Group>
