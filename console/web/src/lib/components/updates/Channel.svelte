<!-- Where this node gets its releases, and whether they install and restart by themselves. Each switch is kept at once. -->
<script lang="ts">
	import { onDestroy } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import FormDialog from "#lib/components/FormDialog.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Section from "#lib/components/list/Section.svelte"
	import Switch from "#lib/components/ui/Switch.svelte"
	import { api } from "#lib/state/api.ts"
	import { field, JobRun, Submit } from "#lib/state/work.svelte.ts"
	import type { Updates } from "#lib/types.ts"

	type Settings = Pick<Updates, "channel" | "channel_name" | "auto_install" | "auto_restart">

	let { updates, reload }: { updates: Updates; reload: () => Promise<void> } = $props()
	let asking = $state(false)
	const saving = new Submit(async () => {})
	const check = new JobRun(() => void reload())
	onDestroy(() => check.dispose())
	const failed = $derived(check.job?.state === "failed" ? check.job.result || "The channel couldn't be checked." : null)

	async function save(change: Partial<Settings>) {
		const { channel, channel_name, auto_install, auto_restart } = updates
		await api("/api/v1/updates/settings", {
			method: "PUT",
			body: { channel, channel_name, auto_install, auto_restart, ...change },
		})
		await reload()
	}
</script>

<Section title="Settings">
	<ErrorNote error={saving.error ?? check.error ?? failed} />
	<List>
		<ListRow name="Update channel" onclick={() => (asking = true)}>
			{#snippet sub()}
				{#if updates.channel}
					<span class="font-mono break-all">{updates.channel}</span>{!updates.channel_name ? " · No name, so nothing installs" : updates.channel_name === updates.channel ? "" : ` · ${updates.channel_name}`}
				{:else}None{/if}
			{/snippet}
		</ListRow>
		{#if updates.channel}
			<ListRow name="Install new releases">
				{#snippet end()}
					<Switch
						checked={updates.auto_install}
						label="Install new releases"
						disabled={saving.busy}
						onchange={(on) => void saving.run(() => save({ auto_install: on }))}
					/>
				{/snippet}
			</ListRow>
			<ListRow name="Restart after installing" sub="Apps stop for about two minutes">
				{#snippet end()}
					<Switch
						checked={updates.auto_restart}
						label="Restart after installing"
						disabled={saving.busy}
						onchange={(on) => void saving.run(() => save({ auto_restart: on }))}
					/>
				{/snippet}
			</ListRow>
		{/if}
	</List>
</Section>

<FormDialog
	bind:open={asking}
	title="Update channel"
	submit="Save"
	action={async (form) => {
		const channel = field(form, "channel").trim()
		await save({ channel, channel_name: field(form, "channel_name").trim() })
		asking = false
		if (channel) void check.start("/api/v1/updates/check")
	}}
>
	<Field
		label="Address"
		name="channel"
		value={updates.channel}
		placeholder="http://files.example.lan/patai"
		hint="Empty for none."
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
</FormDialog>
