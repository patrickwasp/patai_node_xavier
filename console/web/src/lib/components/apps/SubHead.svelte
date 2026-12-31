<!-- The head of a page under an app's: back to the app, by its name. -->
<script lang="ts">
	import PageHead from "#lib/components/PageHead.svelte"
	import { appPath } from "#lib/apps.ts"

	let { name, app, title }: { name: string; app: string; title: string } = $props()
</script>

<PageHead {title} tab="{title} · {app}" back={{ href: appPath(name), label: app }} />
