<!-- A person's devices, for an owner, who can sign them out. Asked for when it opens. -->
<script lang="ts">
	import LogOut from "@lucide/svelte/icons/log-out"
	import { untrack } from "svelte"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Spinner from "#lib/components/Spinner.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as Dialog from "#lib/components/ui/dialog/index.ts"
	import { api, plainError } from "#lib/state/api.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { showing } from "#lib/showing.ts"
	import type { Device, Person } from "#lib/types.ts"
	import DeviceTable from "./DeviceTable.svelte"

	let { person, open = $bindable(false) }: { person: Person; open?: boolean } = $props()

	const list = $derived(resource<Device[]>(`/api/v1/people/${person.id}/devices`))
	let error = $state<string | null>(null)
	$effect(() => {
		if (!open) return
		const r = list
		untrack(() => {
			error = null
			void r.refresh()
		})
	})

	async function signOut(device: Device) {
		error = null
		try {
			await api(`/api/v1/people/${person.id}/devices/${device.id}`, { method: "DELETE" })
			await list.refresh()
		} catch (failure) {
			error = plainError(failure)
		}
	}

	async function signOutEverywhere() {
		error = null
		try {
			await api(`/api/v1/people/${person.id}/devices`, { method: "DELETE" })
			await list.refresh()
		} catch (failure) {
			error = plainError(failure)
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-3xl">
		<Dialog.Header>
			<Dialog.Title>{person.name}'s devices</Dialog.Title>
		</Dialog.Header>
		<ErrorNote error={error ?? list.error} />
		{#if list.data}
			<DeviceTable id="person-devices" devices={list.data} onsignout={signOut} />
		{:else if showing(list) === "loading"}
			<div role="status" class="flex justify-center py-12">
				<Spinner />
				<span class="sr-only">Loading</span>
			</div>
		{:else}
			<Button variant="outline" class="justify-self-start" onclick={() => list.refresh()}>Try again</Button>
		{/if}
		<Dialog.Footer>
			{#if list.data && list.data.length > 0}
				<Button variant="outline" onclick={signOutEverywhere}>
					<LogOut aria-hidden="true" />
					Sign out everywhere
				</Button>
			{/if}
			<Button onclick={() => (open = false)}>Done</Button>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
