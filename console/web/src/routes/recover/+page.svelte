<!-- A recovery code is used on the node's sign-in page: a page load of its own, with its first data. Gone to once this
     page is shown, so a link's preload doesn't leave. -->
<script lang="ts">
	import Spinner from "#lib/components/Spinner.svelte"

	$effect(() => {
		window.location.replace("/_patai/sign-in/?recover=1&next=%2F")
	})
</script>

<main class="grid min-h-svh place-items-center">
	<Spinner />
</main>
