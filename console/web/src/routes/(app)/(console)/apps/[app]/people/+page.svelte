<!-- Who has an app: a switch for each person, the same choice as their apps on People. Owners have every app. -->
<script lang="ts">
	import { page } from "$app/state"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import List from "#lib/components/list/List.svelte"
	import ListRow from "#lib/components/list/ListRow.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import Switch from "#lib/components/ui/Switch.svelte"
	import { STATUS } from "#lib/apps.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { Person, WorkloadStatus } from "#lib/types.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const people = resource<{ people: Person[] }>("/api/v1/people")
	const name = $derived(page.params.app ?? "")
	const app = $derived(status.data?.apps.find((item) => item.name === name))
	let error = $state<string | null>(null)
	let saving = $state<string | null>(null)

	async function give(person: Person, has: boolean) {
		error = null
		saving = person.id
		try {
			const apps = has ? [...person.apps, name] : person.apps.filter((item) => item !== name)
			await api(`/api/v1/people/${person.id}`, { method: "PATCH", body: { apps } })
			await people.refresh()
		} catch (failure) {
			error = plainError(failure)
		} finally {
			saving = null
		}
	}
</script>

{#if app}
	<SubHead {name} app={app.title} title="People" />
	<ErrorNote {error} />
	<List>
		{#each people.data?.people ?? [] as person (person.id)}
			{@const owner = person.role === "owner"}
			<ListRow name={person.name} sub={owner ? "Owner · owners have every app" : "Member"}>
				{#snippet end()}
					<Switch
						checked={owner || person.apps.includes(name)}
						label="{person.name} has {app.title}"
						disabled={owner || saving !== null}
						onchange={(next) => give(person, next)}
					/>
				{/snippet}
			</ListRow>
		{/each}
	</List>
	<Note>
		The same as each person's apps on <a href="/people/" class="underline underline-offset-4">People</a>.
	</Note>
{/if}
