<!-- The file server this node gets its releases from, and whether they install and restart by themselves. -->
<script lang="ts">
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import Panel from "#lib/components/Panel.svelte"
	import Row from "#lib/components/Row.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { Checkbox } from "#lib/components/ui/checkbox/index.ts"
	import { Label } from "#lib/components/ui/label/index.ts"
	import { api } from "#lib/state/api.ts"
	import { field, JobRun } from "#lib/state/work.svelte.ts"
	import type { Updates } from "#lib/types.ts"

	let { updates, reload }: { updates: Updates; reload: () => Promise<void> } = $props()
	let asking = $state(false)
	const run = new JobRun(() => void reload())
	$effect(() => () => run.dispose())
</script>

<Panel title="Update channel">
	<dl class="grid gap-1.5">
		<Row label="Address">
			{#if updates.channel}<code class="font-mono text-xs break-all">{updates.channel}</code>{:else}None{/if}
		</Row>
		{#if updates.channel}
			<Row label="Name">{updates.channel_name || "None, so nothing installs"}</Row>
			<Row label="New releases">{updates.auto_install ? "Install by themselves" : "Wait for a person"}</Row>
			<Row label="Then">{updates.auto_restart ? "Restart straight away" : "Wait for the next restart"}</Row>
		{/if}
	</dl>
	<ErrorNote error={run.error} />
	{#if run.job?.state === "failed"}<ErrorNote error={run.job.result || "The check didn't work."} />{/if}
	<Button variant="outline" class="justify-self-start" onclick={() => (asking = true)}>Change</Button>
	<FormDialog
		bind:open={asking}
		title="Update channel"
		description="The file server this node gets its releases and apps from."
		submit="Save"
		action={async (form) => {
			const channel = field(form, "channel").trim()
			await api("/api/v1/updates/settings", {
				method: "PUT",
				body: {
					channel,
					channel_name: field(form, "channel_name").trim(),
					auto_install: field(form, "auto_install") !== "",
					auto_restart: field(form, "auto_restart") !== "",
				},
			})
			asking = false
			await reload()
			if (channel) void run.start("/api/v1/updates/check")
		}}
	>
		<Field
			label="Address"
			name="channel"
			value={updates.channel}
			placeholder="http://files.example.lan/patai"
			hint="The folder with latest.json. Empty for none."
			inputmode="url"
			autocapitalize="none"
			autocorrect="off"
			spellcheck={false}
		/>
		<Field
			label="Name"
			name="channel_name"
			value={updates.channel_name}
			placeholder="stable"
			hint="Given with the address."
			autocapitalize="none"
			autocorrect="off"
			spellcheck={false}
		/>
		<div class="grid gap-2">
			<Label class="items-center gap-3 leading-snug">
				<Checkbox name="auto_install" checked={updates.auto_install} />
				Install new releases by themselves
			</Label>
			<Label class="items-center gap-3 leading-snug">
				<Checkbox name="auto_restart" checked={updates.auto_restart} />
				Restart straight after, which stops any app
			</Label>
		</div>
	</FormDialog>
</Panel>
