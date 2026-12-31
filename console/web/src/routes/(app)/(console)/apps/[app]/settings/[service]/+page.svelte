<!-- One of an app's services' settings, and the keys it takes. A service another app uses has the same settings there. -->
<script lang="ts">
	import { page } from "$app/state"
	import Secrets from "#lib/components/apps/Secrets.svelte"
	import Settings from "#lib/components/apps/Settings.svelte"
	import SubHead from "#lib/components/apps/SubHead.svelte"
	import Note from "#lib/components/list/Note.svelte"
	import { box } from "#lib/components/list/box.ts"
	import { serviceTitle, sharedWith, STATUS } from "#lib/apps.ts"
	import { resource } from "#lib/state/cache.svelte.ts"
	import type { WorkloadStatus } from "#lib/types.ts"
	import { cn } from "#lib/utils.ts"

	const status = resource<WorkloadStatus>(STATUS)
	const name = $derived(page.params.app ?? "")
	const info = $derived(status.data)
	const app = $derived(info?.apps.find((item) => item.name === name))
	const stack = $derived(info?.stacks.find((item) => item.name === page.params.service))
	const refresh = () => void status.refresh()
	const others = $derived(app && stack && info ? sharedWith(app, stack.name, info) : [])
</script>

{#if app && stack && info}
	<SubHead {name} app={app.title} title={serviceTitle(app, stack.name, info.stacks)} />
	<div class={cn(box, "grid gap-4 p-4")}>
		{#if stack.settings.length > 0}<Settings {stack} onsaved={refresh} />{/if}
		<Secrets {stack} onsaved={refresh} />
	</div>
	{#if others.length}<Note>Shared with {others.join(", ")}: a change is theirs too.</Note>{/if}
{/if}
