<!-- The node's grid (patai_docs notes/app-sign-in.md, 6): each person's apps that are on, with the icon and title from
     its manifest, and nothing else (patai_docs design/node-ui/plan.md, step 4). Account, and for owners the console, are
     in the person menu. An app opens at its own address, a port of the name this page was reached by, in a tab of its
     own. -->
<script lang="ts">
	import Boxes from "@lucide/svelte/icons/boxes"
	import ErrorNote from "#lib/components/ErrorNote.svelte"
	import Muted from "#lib/components/Muted.svelte"
	import { atPort } from "#lib/browser.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import { title } from "#lib/state/node.svelte.ts"
	import type { Me } from "#lib/types.ts"

	const me = resource<Me>("/_patai/api/me")
	const owner = $derived(me.data?.person.role === "owner")
	const mine = $derived(
		(me.data?.apps ?? []).filter((app) => app.port && app.on && (owner || me.data!.person.apps.includes(app.name))),
	)
</script>

<svelte:head><title>{title()}</title></svelte:head>
{#if me.data}
	<h1 class="sr-only">Home</h1>
	<ul class="grid grid-cols-[repeat(auto-fill,minmax(6rem,1fr))] gap-2 py-2">
		{#each mine as app (app.name)}
			<li>
				<a
					href={atPort(app.port ?? "")}
					target="_blank"
					rel="noopener"
					class="grid justify-items-center gap-2 rounded-lg p-2 hover:bg-muted focus-visible:bg-muted"
				>
					<span class="grid size-16 place-items-center overflow-hidden rounded-[15px] border bg-card">
						{#if app.icon}
							<img src={app.icon} alt="" width="64" height="64" class="size-16" />
						{:else}
							<Boxes aria-hidden="true" class="size-7 text-muted-foreground" />
						{/if}
					</span>
					<span class="max-w-full truncate text-sm">{app.title}</span>
				</a>
			</li>
		{/each}
	</ul>
	{#if mine.length === 0}<Muted>{owner ? "No apps on." : "No apps yet. Ask an owner."}</Muted>{/if}
{:else}
	<ErrorNote error={me.error} />
{/if}
