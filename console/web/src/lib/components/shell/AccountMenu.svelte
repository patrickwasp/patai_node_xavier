<!-- The person menu: Account, Console for owners (with the count), Sign out. -->
<script lang="ts">
	import { goto } from "$app/navigation"
	import CircleUser from "@lucide/svelte/icons/circle-user"
	import LogOut from "@lucide/svelte/icons/log-out"
	import Settings2 from "@lucide/svelte/icons/settings-2"
	import NeedsBadge from "#lib/components/NeedsBadge.svelte"
	import { Button } from "#lib/components/ui/button/index.ts"
	import * as DropdownMenu from "#lib/components/ui/dropdown-menu/index.ts"
	import { consoleEntry } from "#lib/console-nav.ts"
	import { roleLabel } from "#lib/labels.ts"
	import { api } from "#lib/state/api.ts"
	import { needsCount } from "#lib/state/needs.svelte.ts"
	import type { Session } from "#lib/types.ts"

	let { session }: { session: Session } = $props()
	const owner = $derived(session.role === "owner")
	const needs = $derived(owner ? needsCount() : 0)

	async function signOut() {
		await api("/api/v1/session", { method: "DELETE" }).catch(() => {})
		window.location.assign("/_patai/sign-in/?next=%2F")
	}
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger>
		{#snippet child({ props })}
			<Button {...props} variant="ghost" size="sm" class="max-w-48">
				<CircleUser aria-hidden="true" />
				<span class="truncate">{session.display_name || session.username}</span>
				{#if needs > 0}<NeedsBadge count={needs} />{/if}
			</Button>
		{/snippet}
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-52">
		<DropdownMenu.Group>
			<DropdownMenu.Label>{roleLabel(session.role)}</DropdownMenu.Label>
			<DropdownMenu.Item onSelect={() => goto("/account/")}>
				<CircleUser aria-hidden="true" />
				Account
			</DropdownMenu.Item>
			{#if owner}
				<DropdownMenu.Item onSelect={() => goto(consoleEntry())}>
					<Settings2 aria-hidden="true" />
					Console
					{#if needs > 0}<NeedsBadge count={needs} class="ml-auto" />{/if}
				</DropdownMenu.Item>
			{/if}
		</DropdownMenu.Group>
		<DropdownMenu.Separator />
		<DropdownMenu.Item onSelect={signOut}>
			<LogOut aria-hidden="true" />
			Sign out
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
