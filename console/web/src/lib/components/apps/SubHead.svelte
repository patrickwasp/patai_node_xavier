<!-- The head of a page under an app's: back to the app, by its name, and the page's own title. -->
<script lang="ts">
	import BackLink from "#lib/components/BackLink.svelte"
	import PageTitle from "#lib/components/PageTitle.svelte"
	import { appPath } from "#lib/apps.ts"
	import { title as tabTitle } from "#lib/state/node.svelte.ts"

	let { name, app, title }: { name: string; app: string; title: string } = $props()
</script>

<svelte:head><title>{tabTitle(`${title} · ${app}`)}</title></svelte:head>
<BackLink href={appPath(name)} class="-mb-3">{app}</BackLink>
<PageTitle>{title}</PageTitle>
