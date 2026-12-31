<!-- Factory reset, for a change of owner: what goes and what stays, then the node's name and the owner's password. The
     node resets and comes back as someone else's, so the page stays on the next owner's claim code. -->
<script lang="ts">
	import Choice from "#lib/components/Choice.svelte"
	import CurrentPassword from "#lib/components/CurrentPassword.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Field from "#lib/components/Field.svelte"
	import Fact from "#lib/components/list/Fact.svelte"
	import List from "#lib/components/list/List.svelte"
	import PageHead from "#lib/components/PageHead.svelte"
	import Resetting from "#lib/components/system/Resetting.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import { api, holdSignIn } from "#lib/state/api.ts"
	import { identity } from "#lib/state/node.svelte.ts"
	import { field, Submit } from "#lib/state/work.svelte.ts"

	const DISK = [
		{ value: "erase", label: "Erase it", hint: "Chats, files, models and images are gone for good." },
		{ value: "keep", label: "Leave it for the next owner", hint: "They choose to keep or erase it." },
	]

	const node = $derived(identity().data)
	let claimCode = $state<string | null>(null)
	let disk = $state("erase")
	const form = new Submit(async (values) => {
		const result = await api<{ claim_code: string }>("/api/v1/factory-reset", {
			method: "POST",
			body: {
				name: field(values, "name"),
				keep_data: disk === "keep",
				current_password: field(values, "current_password"),
			},
		})
		claimCode = result.claim_code
	})
	$effect(() => {
		if (claimCode) return holdSignIn()
	})
</script>

<PageHead title="Factory reset" lede="For a new owner. It can't be undone." />
{#if claimCode}<Resetting code={claimCode} />{/if}
<List>
	<Fact label="Goes" value="People, keys, settings and the node's name" />
	<Fact label="Stays" value="The release it's running" />
</List>
<form onsubmit={form.onsubmit} class="grid max-w-xl gap-4">
	<Choice name="disk" label="The data disk" options={DISK} bind:value={disk} />
	<Field
		label="Type {node?.name ?? 'the node\'s name'}"
		name="name"
		autocomplete="off"
		autocapitalize="none"
		spellcheck={false}
		class="font-mono"
		required
	/>
	<CurrentPassword />
	<ErrorNote error={form.error} />
	<div>
		<Button type="submit" variant="destructive" size="lg" disabled={form.busy}>{form.busy ? "Working…" : "Reset this node"}</Button>
	</div>
</form>
